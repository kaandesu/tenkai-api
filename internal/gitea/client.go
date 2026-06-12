package gitea

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

type Client struct {
	baseURL string
	token   string
	org     string
	http    *http.Client
}

func NewClient(baseURL, token, org string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		org:     org,
		http:    &http.Client{},
	}
}

func (c *Client) do(ctx context.Context, method, path string, body any) ([]byte, int, error) {
	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, 0, fmt.Errorf("marshal request: %w", err)
		}
		bodyReader = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Authorization", "token "+c.token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return data, resp.StatusCode, nil
}

// ForkTemplate creates a new repo from the template under org/slug. Idempotent.
// Returns (repoURL, created, err) where created=true means the repo was just made now.
func (c *Client) ForkTemplate(ctx context.Context, slug, templateOwner, templateRepo string) (string, bool, error) {
	// Check if repo already exists first (idempotent)
	existing, err := c.getRepoURL(ctx, c.org, slug)
	if err == nil {
		log.Printf("[gitea] repo %s/%s already exists: %s", c.org, slug, existing)
		return existing, false, nil
	}

	path := fmt.Sprintf("/api/v1/repos/%s/%s/generate", templateOwner, templateRepo)
	reqBody := generateRepoReq{
		Owner:      c.org,
		Name:       slug,
		Private:    false,
		GitContent: true,
	}
	log.Printf("[gitea] POST %s%s (owner=%s name=%s)", c.baseURL, path, c.org, slug)
	data, status, err := c.do(ctx, http.MethodPost, path, reqBody)
	log.Printf("[gitea] generate response: status=%d body=%s", status, string(data))
	if err != nil {
		return "", false, fmt.Errorf("generate repo: %w", err)
	}
	if status == http.StatusConflict {
		// Race condition — another request created it just now
		url, err := c.getRepoURL(ctx, c.org, slug)
		return url, false, err
	}
	if status != http.StatusCreated && status != http.StatusOK {
		return "", false, fmt.Errorf("generate repo: status=%d body=%s", status, string(data))
	}

	url, err := c.getRepoURL(ctx, c.org, slug)
	return url, true, err
}

// MigrateRepo imports an external git repo (e.g. a public GitHub URL) into the
// org under the given slug as a regular (non-mirror) repo, so the agent can
// commit deployment scaffolding on top. Idempotent. Returns (cloneURL, defaultBranch, created, err).
func (c *Client) MigrateRepo(ctx context.Context, slug, cloneAddr string) (string, string, bool, error) {
	return c.MigrateRepoAuth(ctx, slug, cloneAddr, "", "")
}

// MigrateRepoAuth is like MigrateRepo but authenticates the source clone with
// authUsername/authToken (e.g. "x-access-token" + a GitHub App installation
// token) so private repos can be imported. Empty auth = public behaviour.
func (c *Client) MigrateRepoAuth(ctx context.Context, slug, cloneAddr, authUsername, authToken string) (string, string, bool, error) {
	// Idempotent: if it already exists, return it.
	if info, err := c.getRepoInfo(ctx, c.org, slug); err == nil {
		log.Printf("[gitea] repo %s/%s already exists: %s", c.org, slug, info.CloneURL)
		return info.CloneURL, branchOrMain(info.DefaultBranch), false, nil
	}

	private := authToken != ""
	reqBody := migrateRepoReq{
		CloneAddr:    cloneAddr,
		RepoOwner:    c.org,
		RepoName:     slug,
		Mirror:       false,
		Private:      private,
		Service:      "git",
		AuthUsername: authUsername,
		AuthPassword: authToken,
	}
	log.Printf("[gitea] POST /api/v1/repos/migrate (owner=%s name=%s addr=%s)", c.org, slug, cloneAddr)
	data, status, err := c.do(ctx, http.MethodPost, "/api/v1/repos/migrate", reqBody)
	log.Printf("[gitea] migrate response: status=%d body=%s", status, string(data))
	if err != nil {
		return "", "", false, fmt.Errorf("migrate repo: %w", err)
	}
	if status == http.StatusConflict {
		info, err := c.getRepoInfo(ctx, c.org, slug)
		if err != nil {
			return "", "", false, err
		}
		return info.CloneURL, branchOrMain(info.DefaultBranch), false, nil
	}
	if status != http.StatusCreated && status != http.StatusOK {
		return "", "", false, fmt.Errorf("migrate repo: status=%d body=%s", status, string(data))
	}
	var info repoInfo
	if err := json.Unmarshal(data, &info); err != nil {
		return "", "", false, fmt.Errorf("decode migrate response: %w", err)
	}
	return info.CloneURL, branchOrMain(info.DefaultBranch), true, nil
}

// CreateOrgRepo creates an empty (auto-initialized) repo in the org. Idempotent.
// Returns (cloneURL, err). Used for marketplace templates that ship a compose file.
func (c *Client) CreateOrgRepo(ctx context.Context, slug string) (string, error) {
	return c.createOrgRepo(ctx, slug, false, true)
}

// CreateOrgRepoPrivate creates an empty (NOT auto-initialized) private repo in the
// org. Used for drag-and-drop uploads: the repo is left bare so the upload pipeline
// can `git push` the dropped files as the initial commit without conflicting with an
// auto-generated README. Idempotent. Returns (cloneURL, err).
func (c *Client) CreateOrgRepoPrivate(ctx context.Context, slug string) (string, error) {
	return c.createOrgRepo(ctx, slug, true, false)
}

func (c *Client) createOrgRepo(ctx context.Context, slug string, private, autoInit bool) (string, error) {
	if info, err := c.getRepoInfo(ctx, c.org, slug); err == nil {
		return info.CloneURL, nil
	}
	path := fmt.Sprintf("/api/v1/orgs/%s/repos", c.org)
	body := map[string]any{"name": slug, "private": private, "auto_init": autoInit, "default_branch": "main"}
	data, status, err := c.do(ctx, http.MethodPost, path, body)
	if err != nil {
		return "", fmt.Errorf("create org repo: %w", err)
	}
	if status == http.StatusConflict {
		info, err := c.getRepoInfo(ctx, c.org, slug)
		return info.CloneURL, err
	}
	if status != http.StatusCreated && status != http.StatusOK {
		return "", fmt.Errorf("create org repo: status %d: %s", status, string(data))
	}
	var info repoInfo
	if err := json.Unmarshal(data, &info); err != nil {
		return "", err
	}
	return info.CloneURL, nil
}

func branchOrMain(b string) string {
	if b == "" {
		return "main"
	}
	return b
}

func (c *Client) getRepoInfo(ctx context.Context, owner, repo string) (repoInfo, error) {
	var info repoInfo
	path := fmt.Sprintf("/api/v1/repos/%s/%s", owner, repo)
	data, status, err := c.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return info, err
	}
	if status != http.StatusOK {
		return info, fmt.Errorf("get repo: status %d", status)
	}
	return info, json.Unmarshal(data, &info)
}

func (c *Client) getRepoURL(ctx context.Context, owner, repo string) (string, error) {
	path := fmt.Sprintf("/api/v1/repos/%s/%s", owner, repo)
	data, status, err := c.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return "", err
	}
	if status != http.StatusOK {
		return "", fmt.Errorf("get repo: status %d", status)
	}
	var info repoInfo
	if err := json.Unmarshal(data, &info); err != nil {
		return "", err
	}
	return info.CloneURL, nil
}

func (c *Client) renameRepo(ctx context.Context, owner, oldName, newName string) error {
	if oldName == newName {
		return nil
	}
	path := fmt.Sprintf("/api/v1/repos/%s/%s", owner, oldName)
	_, _, err := c.do(ctx, http.MethodPatch, path, map[string]string{"name": newName})
	return err
}

// WriteFile creates or updates a file in the repo.
func (c *Client) WriteFile(ctx context.Context, slug, filePath, content, commitMsg string) error {
	encoded := base64.StdEncoding.EncodeToString([]byte(content))
	contentsPath := fmt.Sprintf("/api/v1/repos/%s/%s/contents/%s", c.org, slug, filePath)

	log.Printf("[gitea] WriteFile %s/%s/%s", c.org, slug, filePath)

	// Check if file already exists. Use HEAD so this works even on repos with commits.
	// On an empty repo, HEAD is undefined — 404 is fine, falls through to create.
	existing, status, err := c.do(ctx, http.MethodGet, contentsPath+"?ref=HEAD", nil)
	if err != nil {
		return fmt.Errorf("check existing file: %w", err)
	}

	if status == http.StatusOK {
		var fc fileContent
		if jsonErr := json.Unmarshal(existing, &fc); jsonErr == nil && fc.SHA != "" {
			branch := c.defaultBranch(ctx, slug)
			log.Printf("[gitea] file exists (sha=%s), updating on branch=%s", fc.SHA, branch)
			updateResp, status2, err2 := c.do(ctx, http.MethodPut, contentsPath, updateFileReq{
				Message: commitMsg,
				Content: encoded,
				SHA:     fc.SHA,
				Branch:  branch,
			})
			if err2 != nil {
				return fmt.Errorf("update file: %w", err2)
			}
			if status2 == http.StatusOK || status2 == http.StatusCreated {
				return nil
			}
			log.Printf("[gitea] update returned %d body=%s, falling back to create", status2, string(updateResp))
		}
	}

	// Create without specifying branch — Gitea uses the default branch and initializes
	// the repo if it has no commits yet (empty repo case).
	log.Printf("[gitea] creating file %s", filePath)
	respData, status, err := c.do(ctx, http.MethodPost, contentsPath, createFileReq{
		Message: commitMsg,
		Content: encoded,
	})
	if err != nil {
		return fmt.Errorf("create file: %w", err)
	}
	if status == http.StatusCreated || status == http.StatusOK {
		return nil
	}

	// 422 means the file already exists (concurrent write) — fetch SHA and update instead.
	if status == http.StatusUnprocessableEntity {
		log.Printf("[gitea] file already exists (422), fetching SHA to update")
		branch := c.defaultBranch(ctx, slug)
		existing2, status2, err2 := c.do(ctx, http.MethodGet, contentsPath+"?ref="+branch, nil)
		if err2 != nil {
			return fmt.Errorf("fetch existing sha: %w", err2)
		}
		if status2 != http.StatusOK {
			return fmt.Errorf("fetch existing sha: status %d", status2)
		}
		var fc2 fileContent
		if err2 = json.Unmarshal(existing2, &fc2); err2 != nil || fc2.SHA == "" {
			return fmt.Errorf("parse existing sha: %w", err2)
		}
		putResp, status3, err3 := c.do(ctx, http.MethodPut, contentsPath, updateFileReq{
			Message: commitMsg,
			Content: encoded,
			SHA:     fc2.SHA,
			Branch:  branch,
		})
		if err3 != nil {
			return fmt.Errorf("update file: %w", err3)
		}
		if status3 == http.StatusOK || status3 == http.StatusCreated {
			return nil
		}
		return fmt.Errorf("update file: status %d body=%s", status3, string(putResp))
	}

	return fmt.Errorf("create file: status %d body=%s", status, string(respData))
}

// PingRepo fires a single GET to the repo page to wake Gitea up before API operations.
func (c *Client) PingRepo(ctx context.Context, slug string) {
	url := fmt.Sprintf("%s/%s/%s", c.baseURL, c.org, slug)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "token "+c.token)
	resp, err := c.http.Do(req)
	if err == nil {
		resp.Body.Close()
	}
	log.Printf("[gitea] pinged repo %s/%s", c.org, slug)
}

// WaitForBranch polls until the branch exists in the repo or the timeout expires.
func (c *Client) WaitForBranch(ctx context.Context, slug, branch string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	path := fmt.Sprintf("/api/v1/repos/%s/%s/branches/%s", c.org, slug, branch)
	for time.Now().Before(deadline) {
		_, status, err := c.do(ctx, http.MethodGet, path, nil)
		if err == nil && status == http.StatusOK {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(1 * time.Second):
		}
	}
	return fmt.Errorf("branch %s not ready after %s", branch, timeout)
}

// DefaultBranch returns the default branch name for the repo (falls back to "main").
func (c *Client) DefaultBranch(ctx context.Context, slug string) string {
	return c.defaultBranch(ctx, slug)
}

func (c *Client) defaultBranch(ctx context.Context, slug string) string {
	data, status, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/v1/repos/%s/%s", c.org, slug), nil)
	if err != nil || status != http.StatusOK {
		return "main"
	}
	var info struct {
		DefaultBranch string `json:"default_branch"`
	}
	if err := json.Unmarshal(data, &info); err != nil || info.DefaultBranch == "" {
		return "main"
	}
	log.Printf("[gitea] default branch for %s/%s = %s", c.org, slug, info.DefaultBranch)
	return info.DefaultBranch
}

// ReadFile returns the decoded content of a file from the repo.
func (c *Client) ReadFile(ctx context.Context, slug, filePath string) (string, error) {
	path := fmt.Sprintf("/api/v1/repos/%s/%s/contents/%s", c.org, slug, filePath)
	data, status, err := c.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return "", err
	}
	if status != http.StatusOK {
		return "", fmt.Errorf("read file: status %d", status)
	}
	var fc fileContent
	if err := json.Unmarshal(data, &fc); err != nil {
		return "", err
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(fc.Content, "\n", ""))
	if err != nil {
		return "", fmt.Errorf("decode file content: %w", err)
	}
	return string(decoded), nil
}

// CreateIssue creates a Gitea issue and returns its number.
func (c *Client) CreateIssue(ctx context.Context, slug string, issue IssueCreate) (int64, error) {
	path := fmt.Sprintf("/api/v1/repos/%s/%s/issues", c.org, slug)
	data, status, err := c.do(ctx, http.MethodPost, path, issue)
	if err != nil {
		return 0, fmt.Errorf("create issue: %w", err)
	}
	if status != http.StatusCreated {
		return 0, fmt.Errorf("create issue: status %d: %s", status, string(data))
	}
	var resp createIssueResp
	if err := json.Unmarshal(data, &resp); err != nil {
		return 0, err
	}
	return resp.Number, nil
}

// ListIssues returns issues for the repo filtered by state ("open", "closed", "all").
func (c *Client) ListIssues(ctx context.Context, slug, state string) ([]Issue, error) {
	path := fmt.Sprintf("/api/v1/repos/%s/%s/issues?type=issues&state=%s&limit=50", c.org, slug, state)
	data, status, err := c.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("list issues: status %d", status)
	}
	var issues []Issue
	if err := json.Unmarshal(data, &issues); err != nil {
		return nil, err
	}
	return issues, nil
}

// GetIssueComments returns comments on an issue.
func (c *Client) GetIssueComments(ctx context.Context, slug string, issueID int64) ([]Comment, error) {
	path := fmt.Sprintf("/api/v1/repos/%s/%s/issues/%d/comments", c.org, slug, issueID)
	data, status, err := c.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("get comments: status %d", status)
	}
	var comments []Comment
	if err := json.Unmarshal(data, &comments); err != nil {
		return nil, err
	}
	return comments, nil
}

// UpdateIssueLabels adds and removes labels on an issue.
func (c *Client) UpdateIssueLabels(ctx context.Context, slug string, issueID int64, add []string, remove []string) error {
	existingLabels, err := c.getRepoLabels(ctx, slug)
	if err != nil {
		return err
	}
	nameToID := make(map[string]int64, len(existingLabels))
	for _, l := range existingLabels {
		nameToID[l.Name] = l.ID
	}

	if len(add) > 0 {
		var ids []int64
		for _, name := range add {
			if id, ok := nameToID[name]; ok {
				ids = append(ids, id)
			}
		}
		if len(ids) > 0 {
			path := fmt.Sprintf("/api/v1/repos/%s/%s/issues/%d/labels", c.org, slug, issueID)
			if _, _, err := c.do(ctx, http.MethodPost, path, addLabelReq{Labels: ids}); err != nil {
				return fmt.Errorf("add labels: %w", err)
			}
		}
	}

	if len(remove) > 0 {
		for _, name := range remove {
			if id, ok := nameToID[name]; ok {
				path := fmt.Sprintf("/api/v1/repos/%s/%s/issues/%d/labels/%d", c.org, slug, issueID, id)
				if _, _, err := c.do(ctx, http.MethodDelete, path, nil); err != nil {
					return fmt.Errorf("remove label %s: %w", name, err)
				}
			}
		}
	}
	return nil
}

func (c *Client) getRepoLabels(ctx context.Context, slug string) ([]Label, error) {
	path := fmt.Sprintf("/api/v1/repos/%s/%s/labels?limit=50", c.org, slug)
	data, status, err := c.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("get labels: status %d", status)
	}
	var labels []Label
	return labels, json.Unmarshal(data, &labels)
}

// EnsureLabels creates required labels on the repo if they don't exist.
func (c *Client) EnsureLabels(ctx context.Context, slug string) error {
	required := []struct {
		name  string
		color string
	}{
		{"requested", "#e11d48"},
		{"inputed", "#f59e0b"},
		{"validated", "#10b981"},
		{"in-progress", "#3b82f6"},
		{"completed", "#6366f1"},
		{"pending", "#f97316"},
		{"approved", "#22c55e"},
		{"rejected", "#ef4444"},
	}

	existing, err := c.getRepoLabels(ctx, slug)
	if err != nil {
		return err
	}
	existingNames := make(map[string]bool, len(existing))
	for _, l := range existing {
		existingNames[l.Name] = true
	}

	path := fmt.Sprintf("/api/v1/repos/%s/%s/labels", c.org, slug)
	for _, req := range required {
		if existingNames[req.name] {
			continue
		}
		if _, _, err := c.do(ctx, http.MethodPost, path, createLabelReq{Name: req.name, Color: req.color}); err != nil {
			return fmt.Errorf("create label %s: %w", req.name, err)
		}
	}
	return nil
}

// GetLabelIDs returns the IDs for the given label names (creates them if missing).
func (c *Client) GetOrCreateLabelIDs(ctx context.Context, slug string, names []string) ([]int64, error) {
	if err := c.EnsureLabels(ctx, slug); err != nil {
		return nil, err
	}
	labels, err := c.getRepoLabels(ctx, slug)
	if err != nil {
		return nil, err
	}
	nameToID := make(map[string]int64, len(labels))
	for _, l := range labels {
		nameToID[l.Name] = l.ID
	}
	ids := make([]int64, 0, len(names))
	for _, name := range names {
		if id, ok := nameToID[name]; ok {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// CloseIssue closes a Gitea issue.
func (c *Client) CloseIssue(ctx context.Context, slug string, issueID int64) error {
	path := fmt.Sprintf("/api/v1/repos/%s/%s/issues/%d", c.org, slug, issueID)
	_, status, err := c.do(ctx, http.MethodPatch, path, map[string]string{"state": "closed"})
	if err != nil {
		return fmt.Errorf("close issue: %w", err)
	}
	if status != http.StatusCreated && status != http.StatusOK {
		return fmt.Errorf("close issue: status %d", status)
	}
	return nil
}

// PostComment posts a comment on an issue.
func (c *Client) PostComment(ctx context.Context, slug string, issueID int64, body string) error {
	path := fmt.Sprintf("/api/v1/repos/%s/%s/issues/%d/comments", c.org, slug, issueID)
	_, status, err := c.do(ctx, http.MethodPost, path, createCommentReq{Body: body})
	if err != nil {
		return fmt.Errorf("post comment: %w", err)
	}
	if status != http.StatusCreated {
		return fmt.Errorf("post comment: status %d", status)
	}
	return nil
}
