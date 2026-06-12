package projects

import (
	"context"
	"fmt"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/crypto"
	"founders-toolkit-api/internal/database"
	gh "founders-toolkit-api/internal/github"
	"founders-toolkit-api/internal/response"
	"founders-toolkit-api/models"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// githubRepoRef identifies a private repo to import via a GitHub App installation.
type githubRepoRef struct {
	InstallationID int64
	RepoID         int64
	FullName       string // owner/repo
	CloneURL       string
	DefaultBranch  string
}

// Name returns the repo portion of owner/repo.
func (r githubRepoRef) Name() string {
	if i := strings.LastIndex(r.FullName, "/"); i >= 0 {
		return r.FullName[i+1:]
	}
	return r.FullName
}

// installationTokenFor mints a GitHub App installation token for a private
// project, or returns "" for public projects (no GitHub App needed).
func installationTokenFor(ctx context.Context, p *models.Project) (string, error) {
	if p.GithubInstallationID == 0 {
		return "", nil
	}
	client := gh.Shared()
	if !client.Configured() {
		return "", fmt.Errorf("github app not configured")
	}
	token, _, err := client.InstallationToken(ctx, p.GithubInstallationID)
	return token, err
}

// --- OAuth-style state signing (binds the install callback to a user) ---

func signState(userID int64) (string, error) {
	payload := fmt.Sprintf("%d:%d", userID, time.Now().Add(15*time.Minute).Unix())
	return crypto.Encrypt(payload, secretKey())
}

func verifyState(state string) (int64, error) {
	plain, err := crypto.Decrypt(state, secretKey())
	if err != nil {
		return 0, fmt.Errorf("invalid state")
	}
	parts := strings.SplitN(plain, ":", 2)
	if len(parts) != 2 {
		return 0, fmt.Errorf("malformed state")
	}
	userID, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("bad state user")
	}
	exp, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return 0, fmt.Errorf("state expired")
	}
	return userID, nil
}

func frontendRedirect(ok bool) string {
	base := os.Getenv("FRONTEND_URL")
	if base == "" {
		base = "https://tenkai.kampai.dev"
	}
	status := "connected"
	if !ok {
		status = "error"
	}
	return strings.TrimRight(base, "/") + "/projects?github=" + status
}

// --- Handlers ---

// GithubInstallURL returns the GitHub App install URL (frontend opens it).
// The signed state binds the resulting installation to this user.
func GithubInstallURL() gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)
		client := gh.Shared()
		if !client.Configured() {
			response.Respond(c, http.StatusServiceUnavailable, "GitHub App not configured", nil)
			return
		}
		state, err := signState(user.ID)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to start install", nil)
			return
		}
		install := fmt.Sprintf("https://github.com/apps/%s/installations/new?state=%s",
			client.AppSlug(), url.QueryEscape(state))
		response.Respond(c, http.StatusOK, "Install URL", gin.H{"url": install})
	}
}

// GithubCallback handles GitHub's redirect after install. No AuthenticateUser:
// the caller is GitHub, authenticated via the signed state param.
func GithubCallback(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, err := verifyState(c.Query("state"))
		if err != nil {
			c.Redirect(http.StatusFound, frontendRedirect(false))
			return
		}
		installationID, err := strconv.ParseInt(c.Query("installation_id"), 10, 64)
		if err != nil {
			c.Redirect(http.StatusFound, frontendRedirect(false))
			return
		}
		client := gh.Shared()
		if !client.Configured() {
			c.Redirect(http.StatusFound, frontendRedirect(false))
			return
		}
		inst, err := client.GetInstallation(c.Request.Context(), installationID)
		if err != nil {
			c.Redirect(http.StatusFound, frontendRedirect(false))
			return
		}
		_ = db.UpsertGithubInstallation(&models.GithubInstallation{
			UserID:         userID,
			InstallationID: installationID,
			AccountLogin:   inst.Account.Login,
			AccountType:    inst.Account.Type,
		})
		// For "selected" installs, auto-create a draft project per granted repo so
		// the user lands on Projects with chat threads ready to deploy. ("all"
		// installs could be hundreds of repos — those use the manual picker.)
		if inst.RepositorySelection == "selected" {
			go createDraftsForInstallation(db, userID, installationID)
		}
		c.Redirect(http.StatusFound, frontendRedirect(true))
	}
}

// createDraftsForInstallation lists an installation's repos and creates a draft
// project for each one the user doesn't already have. Best-effort (logs only).
func createDraftsForInstallation(db *database.Service, userID, installationID int64) {
	client := gh.Shared()
	if !client.Configured() {
		return
	}
	repos, err := client.ListInstallationRepos(context.Background(), installationID)
	if err != nil {
		log.Printf("[github] list repos for drafts failed (inst=%d): %v", installationID, err)
		return
	}
	for _, r := range repos {
		if _, err := db.GetProjectByGithubRepoID(userID, r.ID); err == nil {
			continue // already connected
		}
		if _, err := CreateDraftProject(db, userID, githubRepoRef{
			InstallationID: installationID,
			RepoID:         r.ID,
			FullName:       r.FullName,
			CloneURL:       r.CloneURL,
			DefaultBranch:  r.DefaultBranch,
		}); err != nil {
			log.Printf("[github] create draft for %s failed: %v", r.FullName, err)
		}
	}
}

// DeployDraftProject handles POST /projects/:slug/deploy-draft — start the
// import→analyze→deploy pipeline for a connected-but-undeployed draft.
func DeployDraftProject(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, user, ok := ownedProject(c, db)
		if !ok {
			return
		}
		if p.Status != "draft" {
			response.Respond(c, http.StatusConflict, "Project already started", nil)
			return
		}
		if cost := DeployCost(appCfg); user.Credits < int64(cost) {
			c.AbortWithStatusJSON(http.StatusPaymentRequired, gin.H{
				"error": "insufficient credits", "required": cost, "available": user.Credits,
			})
			return
		}
		if err := DeployDraft(db, appCfg, user.ID, &p); err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to start deploy", nil)
			return
		}
		response.Respond(c, http.StatusAccepted, "Deploy started", nil)
	}
}

// ListGithubInstallations returns the caller's connected installations.
func ListGithubInstallations(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)
		insts, err := db.ListGithubInstallationsByUser(user.ID)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to list installations", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Installations", insts)
	}
}

// ListGithubRepos returns the repos accessible to an installation the caller owns.
func ListGithubRepos(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)
		installationID, err := strconv.ParseInt(c.Query("installation_id"), 10, 64)
		if err != nil {
			response.Respond(c, http.StatusBadRequest, "installation_id required", nil)
			return
		}
		if _, err := db.GetGithubInstallationForUser(user.ID, installationID); err != nil {
			response.Respond(c, http.StatusNotFound, "Installation not found", nil)
			return
		}
		client := gh.Shared()
		if !client.Configured() {
			response.Respond(c, http.StatusServiceUnavailable, "GitHub App not configured", nil)
			return
		}
		repos, err := client.ListInstallationRepos(c.Request.Context(), installationID)
		if err != nil {
			response.Respond(c, http.StatusBadGateway, "Failed to list repos", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Repos", repos)
	}
}

// resolvePrivateRepo verifies the installation belongs to the user and the repo
// is accessible, returning a githubRepoRef for import.
func resolvePrivateRepo(ctx context.Context, db *database.Service, userID, installationID int64, repoFullName string) (githubRepoRef, error) {
	var ref githubRepoRef
	if _, err := db.GetGithubInstallationForUser(userID, installationID); err != nil {
		return ref, fmt.Errorf("installation not found")
	}
	client := gh.Shared()
	if !client.Configured() {
		return ref, fmt.Errorf("github app not configured")
	}
	repos, err := client.ListInstallationRepos(ctx, installationID)
	if err != nil {
		return ref, err
	}
	want := strings.ToLower(strings.TrimSpace(repoFullName))
	for _, r := range repos {
		if strings.ToLower(r.FullName) == want {
			return githubRepoRef{
				InstallationID: installationID,
				RepoID:         r.ID,
				FullName:       r.FullName,
				CloneURL:       r.CloneURL,
				DefaultBranch:  r.DefaultBranch,
			}, nil
		}
	}
	return ref, fmt.Errorf("repo %q not accessible to this installation", repoFullName)
}
