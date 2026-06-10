// Package github is a minimal GitHub App client. It mints short-lived
// installation access tokens so Tenkai can clone private repos over HTTPS at
// the two points that touch GitHub directly: the Gitea migrate at import and
// the supervisor origin-fetch at resync. Everything downstream talks to Gitea.
package github

import (
	"bytes"
	"context"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const apiBase = "https://api.github.com"

// Client talks to the GitHub App + installation APIs. Safe for concurrent use.
type Client struct {
	appID         string
	appSlug       string
	webhookSecret string
	privateKey    *rsa.PrivateKey
	http          *http.Client

	mu    sync.Mutex
	cache map[int64]cachedToken // installationID -> token
}

type cachedToken struct {
	token     string
	expiresAt time.Time
}

var (
	shared   *Client
	sharedMu sync.Mutex
)

// Shared returns a process-wide client built from env, so the installation
// token cache is shared across callers in the same process. Returns nil when
// the GitHub App is not configured (public-repo flow is unaffected).
func Shared() *Client {
	sharedMu.Lock()
	defer sharedMu.Unlock()
	if shared != nil {
		return shared
	}
	c, err := NewFromEnv()
	if err != nil {
		return nil
	}
	shared = c
	return shared
}

// NewFromEnv builds a Client from GITHUB_APP_* env vars. Returns an error when
// the App ID / slug / private key are missing or the key cannot be parsed.
func NewFromEnv() (*Client, error) {
	appID := strings.TrimSpace(os.Getenv("GITHUB_APP_ID"))
	appSlug := strings.TrimSpace(os.Getenv("GITHUB_APP_SLUG"))
	pemKey := os.Getenv("GITHUB_APP_PRIVATE_KEY")
	if appID == "" || appSlug == "" || strings.TrimSpace(pemKey) == "" {
		return nil, fmt.Errorf("github app not configured")
	}
	key, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(pemKey))
	if err != nil {
		return nil, fmt.Errorf("parse GITHUB_APP_PRIVATE_KEY: %w", err)
	}
	return &Client{
		appID:         appID,
		appSlug:       appSlug,
		webhookSecret: os.Getenv("GITHUB_APP_WEBHOOK_SECRET"),
		privateKey:    key,
		http:          &http.Client{Timeout: 20 * time.Second},
		cache:         map[int64]cachedToken{},
	}, nil
}

// Configured reports whether the App is usable. nil receiver is safe.
func (c *Client) Configured() bool { return c != nil && c.privateKey != nil }

// AppSlug is the App's URL slug, used to build the install URL.
func (c *Client) AppSlug() string { return c.appSlug }

// WebhookSecret is exposed for the (future) webhook signature check.
func (c *Client) WebhookSecret() string { return c.webhookSecret }

// appJWT mints a short-lived RS256 JWT identifying the App itself. GitHub
// caps the lifetime at 10 minutes; iat is set 60s in the past for clock drift.
func (c *Client) appJWT() (string, error) {
	now := time.Now()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.RegisteredClaims{
		Issuer:    c.appID,
		IssuedAt:  jwt.NewNumericDate(now.Add(-60 * time.Second)),
		ExpiresAt: jwt.NewNumericDate(now.Add(9 * time.Minute)),
	})
	return tok.SignedString(c.privateKey)
}

// InstallationToken returns a cached or freshly-minted installation access
// token (valid ~1h). Tokens are refreshed ~5 min before expiry.
func (c *Client) InstallationToken(ctx context.Context, installationID int64) (string, time.Time, error) {
	c.mu.Lock()
	if t, ok := c.cache[installationID]; ok && time.Until(t.expiresAt) > 5*time.Minute {
		c.mu.Unlock()
		return t.token, t.expiresAt, nil
	}
	c.mu.Unlock()

	appJWT, err := c.appJWT()
	if err != nil {
		return "", time.Time{}, err
	}
	path := fmt.Sprintf("/app/installations/%d/access_tokens", installationID)
	data, status, err := c.do(ctx, http.MethodPost, path, appJWT, nil)
	if err != nil {
		return "", time.Time{}, err
	}
	if status != http.StatusCreated {
		return "", time.Time{}, fmt.Errorf("installation token: status=%d body=%s", status, string(data))
	}
	var resp struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return "", time.Time{}, fmt.Errorf("decode installation token: %w", err)
	}

	c.mu.Lock()
	c.cache[installationID] = cachedToken{token: resp.Token, expiresAt: resp.ExpiresAt}
	c.mu.Unlock()
	return resp.Token, resp.ExpiresAt, nil
}

// Installation is the account a GitHub App is installed on.
type Installation struct {
	ID      int64 `json:"id"`
	Account struct {
		Login string `json:"login"`
		Type  string `json:"type"` // "User" | "Organization"
	} `json:"account"`
	RepositorySelection string `json:"repository_selection"` // "all" | "selected"
}

// GetInstallation fetches an installation's account identity (App JWT auth).
func (c *Client) GetInstallation(ctx context.Context, installationID int64) (*Installation, error) {
	appJWT, err := c.appJWT()
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("/app/installations/%d", installationID)
	data, status, err := c.do(ctx, http.MethodGet, path, appJWT, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("get installation: status=%d body=%s", status, string(data))
	}
	var inst Installation
	if err := json.Unmarshal(data, &inst); err != nil {
		return nil, fmt.Errorf("decode installation: %w", err)
	}
	return &inst, nil
}

// Repo is a repository accessible to an installation.
type Repo struct {
	ID            int64  `json:"id"`
	FullName      string `json:"full_name"`
	Private       bool   `json:"private"`
	DefaultBranch string `json:"default_branch"`
	CloneURL      string `json:"clone_url"` // https://github.com/owner/repo.git
}

// ListInstallationRepos returns every repo the installation can access, paging
// through the installation-token-scoped /installation/repositories endpoint.
func (c *Client) ListInstallationRepos(ctx context.Context, installationID int64) ([]Repo, error) {
	token, _, err := c.InstallationToken(ctx, installationID)
	if err != nil {
		return nil, err
	}
	var repos []Repo
	for page := 1; ; page++ {
		path := fmt.Sprintf("/installation/repositories?per_page=100&page=%d", page)
		data, status, err := c.do(ctx, http.MethodGet, path, "", &token)
		if err != nil {
			return nil, err
		}
		if status != http.StatusOK {
			return nil, fmt.Errorf("list repos: status=%d body=%s", status, string(data))
		}
		var resp struct {
			TotalCount   int    `json:"total_count"`
			Repositories []Repo `json:"repositories"`
		}
		if err := json.Unmarshal(data, &resp); err != nil {
			return nil, fmt.Errorf("decode repos: %w", err)
		}
		repos = append(repos, resp.Repositories...)
		if len(resp.Repositories) < 100 {
			break
		}
	}
	return repos, nil
}

// AuthedCloneURL injects an installation token into an https GitHub clone URL,
// e.g. https://x-access-token:<token>@github.com/owner/repo.git
func AuthedCloneURL(rawURL, token string) string {
	if token == "" {
		return rawURL
	}
	u := strings.TrimPrefix(rawURL, "https://")
	u = strings.TrimPrefix(u, "http://")
	return "https://x-access-token:" + token + "@" + u
}

// do issues a request to the GitHub API. Provide either a bearer App JWT
// (appJWT non-empty) or an installation token (instToken non-nil).
func (c *Client) do(ctx context.Context, method, path, appJWT string, instToken *string) ([]byte, int, error) {
	var body io.Reader
	if method == http.MethodPost {
		body = bytes.NewReader([]byte("{}"))
	}
	req, err := http.NewRequestWithContext(ctx, method, apiBase+path, body)
	if err != nil {
		return nil, 0, err
	}
	if appJWT != "" {
		req.Header.Set("Authorization", "Bearer "+appJWT)
	} else if instToken != nil {
		req.Header.Set("Authorization", "token "+*instToken)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return data, resp.StatusCode, nil
}
