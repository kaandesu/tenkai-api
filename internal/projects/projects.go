// Package projects implements the Tenkai project lifecycle: import a user's
// repo, run the dockerize/analyze agent, deploy to Coolify, and manage env vars
// and add-ons. It reuses the slug-keyed build_tasks/deploy_tasks queues, the
// supervisor, and the deployer.
package projects

import (
	"context"
	"crypto/rand"
	"fmt"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/gitea"
	"founders-toolkit-api/models"
	"math/big"
	"os"
	"regexp"
	"strings"

	"github.com/google/uuid"
)

func giteaClient(appCfg *config.AppConfig) *gitea.Client {
	return gitea.NewClient(appCfg.Gitea.URL, os.Getenv("GITEA_TOKEN"), appCfg.Gitea.Org)
}

// secretKey is the master key for env-var encryption. Prefers TENKAI_SECRET_KEY,
// then VIBECLOUD_SECRET_KEY (legacy name), then HMAC_SECRET.
func secretKey() string {
	if k := os.Getenv("TENKAI_SECRET_KEY"); k != "" {
		return k
	}
	if k := os.Getenv("VIBECLOUD_SECRET_KEY"); k != "" {
		return k
	}
	return os.Getenv("HMAC_SECRET")
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

const slugAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"

// randSuffix returns n random characters from slugAlphabet using crypto/rand.
func randSuffix(n int) string {
	b := make([]byte, n)
	for i := range b {
		idx, _ := rand.Int(rand.Reader, big.NewInt(int64(len(slugAlphabet))))
		b[i] = slugAlphabet[idx.Int64()]
	}
	return string(b)
}

// uniqueSlug derives a globally-unique slug from name (or origin URL).
// Every slug always gets a 4-char random alphanumeric suffix so each deploy
// of the same repo gets a distinct identity and subdomain.
func uniqueSlug(db *database.Service, name string) string {
	base := slugRe.ReplaceAllString(strings.ToLower(strings.TrimSpace(name)), "-")
	base = strings.Trim(base, "-")
	if base == "" {
		base = "app"
	}
	if len(base) > 35 {
		base = base[:35]
	}
	for {
		slug := fmt.Sprintf("%s-%s", base, randSuffix(4))
		if _, err := db.GetProjectBySlug(slug); err != nil {
			return slug
		}
	}
}

// nameFromGitURL extracts a sensible project name from a GitHub URL.
func nameFromGitURL(url string) string {
	url = strings.TrimSuffix(strings.TrimRight(url, "/"), ".git")
	parts := strings.Split(url, "/")
	if len(parts) == 0 {
		return "app"
	}
	return parts[len(parts)-1]
}

// queueAnalyze creates a build task that the supervisor will pick up to run the
// dockerize playbook against the project's Gitea repo.
func queueAnalyze(db *database.Service, p *models.Project) error {
	pid := p.ID
	task := &models.BuildTask{
		ID:          uuid.New().String(),
		CompanyID:   0, // projects are not companies; routing is by slug
		CompanySlug: p.Slug,
		ProjectID:   &pid,
		TaskType:    "analyze",
		RepoURL:     p.GiteaRepoURL,
		Status:      "queued",
		MaxRetries:  9,
	}
	return db.CreateBuildTask(task)
}

// queueResync creates a build task for the smart resync path: pull + diff check,
// agent only if scaffold-relevant files changed.
func queueResync(db *database.Service, p *models.Project) error {
	pid := p.ID
	task := &models.BuildTask{
		ID:          uuid.New().String(),
		CompanyID:   0,
		CompanySlug: p.Slug,
		ProjectID:   &pid,
		TaskType:    "resync",
		RepoURL:     p.GiteaRepoURL,
		Status:      "queued",
		MaxRetries:  3,
	}
	return db.CreateBuildTask(task)
}

// queueAutoSync creates a build task for the push-triggered, agentless sync:
// merge the latest origin on top of our scaffolding and redeploy from HEAD.
// Unlike resync it never falls back to the agent, so it stays free.
func queueAutoSync(db *database.Service, p *models.Project) error {
	pid := p.ID
	task := &models.BuildTask{
		ID:          uuid.New().String(),
		CompanyID:   0,
		CompanySlug: p.Slug,
		ProjectID:   &pid,
		TaskType:    "autosync",
		RepoURL:     p.GiteaRepoURL,
		Status:      "queued",
		MaxRetries:  1,
	}
	return db.CreateBuildTask(task)
}

// queueInjectAnalytics creates a build task that runs the agent to inject the
// PostHog snippet into the project's code based on its detected stack.
func queueInjectAnalytics(db *database.Service, p *models.Project) error {
	pid := p.ID
	task := &models.BuildTask{
		ID:          uuid.New().String(),
		CompanyID:   0,
		CompanySlug: p.Slug,
		ProjectID:   &pid,
		TaskType:    "inject_analytics",
		RepoURL:     p.GiteaRepoURL,
		Status:      "queued",
		MaxRetries:  2,
	}
	return db.CreateBuildTask(task)
}

// queueDeploy creates a deploy task for the project (used by redeploy/env/addon flows).
func queueDeploy(db *database.Service, p *models.Project) error {
	active, err := db.HasActiveDeployTask(p.Slug)
	if err != nil {
		return err
	}
	if active {
		return nil
	}
	pid := p.ID
	return db.CreateDeployTask(&models.DeployTask{
		ID:          uuid.New().String(),
		CompanyID:   0,
		CompanySlug: p.Slug,
		ProjectID:   &pid,
		Status:      "queued",
		MaxRetries:  3,
	})
}

// importGiteaRepo migrates the user's public repo into our Gitea org. Returns the
// authenticated clone URL the supervisor/deployer use plus the default branch.
func importGiteaRepo(ctx context.Context, appCfg *config.AppConfig, slug, originURL string) (repoURL, branch string, err error) {
	return importGiteaRepoAuth(ctx, appCfg, slug, originURL, "")
}

// importGiteaRepoAuth is importGiteaRepo with an optional GitHub App installation
// token, used to migrate private source repos over HTTPS. Empty token = public.
func importGiteaRepoAuth(ctx context.Context, appCfg *config.AppConfig, slug, originURL, installationToken string) (repoURL, branch string, err error) {
	gc := giteaClient(appCfg)
	authUser := ""
	if installationToken != "" {
		authUser = "x-access-token"
	}
	repoURL, branch, _, err = gc.MigrateRepoAuth(ctx, slug, originURL, authUser, installationToken)
	if err != nil {
		return "", "", err
	}
	gc.PingRepo(ctx, slug)
	if lblErr := gc.EnsureLabels(ctx, slug); lblErr != nil {
		_ = lblErr // non-fatal
	}
	return repoURL, branch, nil
}
