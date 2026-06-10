package projects

import (
	"context"
	"encoding/json"
	"fmt"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/crypto"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/models"
	"log"
	"os"
	"strings"
)

// This file holds the reusable project operations shared by the HTTP handlers
// and the chat tools, so the chatbot can drive the full lifecycle.

// StartImport creates a project from a public git URL and kicks off the
// import + analyze pipeline asynchronously. Returns the created project.
func StartImport(db *database.Service, appCfg *config.AppConfig, userID int64, originURL, name string) (models.Project, error) {
	origin := strings.TrimSpace(originURL)
	if name = strings.TrimSpace(name); name == "" {
		name = nameFromGitURL(origin)
	}
	p := models.Project{
		UserID:    userID,
		Slug:      uniqueSlug(db, name),
		Name:      name,
		Source:    "github",
		OriginURL: origin,
		Status:    "importing",
	}
	return startImport(db, appCfg, p)
}

// CreateDraftProject records a private GitHub repo as a "draft" project — it is
// connected but not yet deployed. No clone, no credit charge. A greeting is
// seeded into the project's chat thread offering to deploy it. The deploy is
// kicked off later by DeployDraft (from the chat's Deploy button).
func CreateDraftProject(db *database.Service, userID int64, repo githubRepoRef) (models.Project, error) {
	name := repo.Name()
	p := models.Project{
		UserID:               userID,
		Slug:                 uniqueSlug(db, name),
		Name:                 name,
		Source:               "github",
		OriginURL:            repo.CloneURL,
		DefaultBranch:        repo.DefaultBranch,
		Status:               "draft",
		GithubInstallationID: repo.InstallationID,
		GithubRepoFullName:   repo.FullName,
		GithubRepoID:         repo.RepoID,
		IsPrivate:            true,
	}
	if err := db.CreateProject(&p); err != nil {
		return p, err
	}
	seedDraftGreeting(db, &p)
	return p, nil
}

// seedDraftGreeting drops an assistant message into the draft's chat thread with
// a deploy_prompt widget that renders the Deploy button.
func seedDraftGreeting(db *database.Service, p *models.Project) {
	label := p.GithubRepoFullName
	if label == "" {
		label = p.Name
	}
	content := fmt.Sprintf(
		"I connected **%s** from GitHub. Whenever you're ready, I'll dockerize it and ship it live — no config needed to start.\n\n<deploy_prompt>{\"slug\":\"%s\"}</deploy_prompt>",
		label, p.Slug,
	)
	if err := db.SaveTenkaiMessage(&models.TenkaiMessage{
		UserID: p.UserID, ProjectID: &p.ID, Role: "assistant", Content: content,
	}); err != nil {
		log.Printf("[projects] seed draft greeting failed for %s: %v", p.Slug, err)
	}
}

// DeployDraft transitions a draft project into the live import→analyze→deploy
// pipeline. Charges the deploy (like a first deploy) and runs it asynchronously.
func DeployDraft(db *database.Service, appCfg *config.AppConfig, userID int64, p *models.Project) error {
	_ = db.ChargeCredits(userID, DeployCost(appCfg), "deploy", p.Slug, &p.ID)
	_ = db.UpdateProjectStatus(p.ID, "importing", "")
	pc := *p
	pc.Status = "importing"
	go runImportPipeline(db, appCfg, pc)
	return nil
}

// startImport persists the project, charges the deploy, and runs the async
// import (minting a GitHub App token first for private repos).
func startImport(db *database.Service, appCfg *config.AppConfig, p models.Project) (models.Project, error) {
	if err := db.CreateProject(&p); err != nil {
		return p, err
	}

	// Importing kicks off the first deploy — charge it (ledger row kind=deploy).
	_ = db.ChargeCredits(p.UserID, DeployCost(appCfg), "deploy", p.Slug, &p.ID)

	go runImportPipeline(db, appCfg, p)

	return p, nil
}

// runImportPipeline clones the repo into Gitea (authenticating private repos
// with a GitHub App token) and queues the analyze step. Runs in a goroutine.
func runImportPipeline(db *database.Service, appCfg *config.AppConfig, p models.Project) {
	ctx := context.Background()
	token, err := installationTokenFor(ctx, &p)
	if err != nil {
		log.Printf("[projects] import failed for %s: %v", p.Slug, err)
		_ = db.UpdateProjectStatus(p.ID, "failed", "github auth failed: "+err.Error())
		return
	}
	repoURL, branch, err := importGiteaRepoAuth(ctx, appCfg, p.Slug, p.OriginURL, token)
	if err != nil {
		log.Printf("[projects] import failed for %s: %v", p.Slug, err)
		_ = db.UpdateProjectStatus(p.ID, "failed", "import failed: "+err.Error())
		return
	}
	p.GiteaRepoURL = repoURL
	p.DefaultBranch = branch
	p.Status = "analyzing"
	if err := db.UpdateProject(&p); err != nil {
		log.Printf("[projects] update after import failed for %s: %v", p.Slug, err)
		return
	}
	if err := queueAnalyze(db, &p); err != nil {
		log.Printf("[projects] queueAnalyze failed for %s: %v", p.Slug, err)
		_ = db.UpdateProjectStatus(p.ID, "failed", "could not queue analysis")
	}
}

// DeployCost is the credit cost of a user-initiated deploy/redeploy.
func DeployCost(appCfg *config.AppConfig) int {
	if appCfg.Billing.DeployCost > 0 {
		return appCfg.Billing.DeployCost
	}
	return 50
}

// AutoSyncCost is the credit cost of a single push-triggered auto-deploy.
func AutoSyncCost(appCfg *config.AppConfig) int {
	if appCfg.Billing.AutoSyncCost > 0 {
		return appCfg.Billing.AutoSyncCost
	}
	return 20
}

// QueueDeploy queues a (re)deploy for a project — FREE/internal (used by env +
// add-on changes). Does NOT charge credits.
func QueueDeploy(db *database.Service, p *models.Project) error {
	return queueDeploy(db, p)
}

// Redeploy is a user-initiated redeploy — charges credits + records the ledger.
func Redeploy(db *database.Service, appCfg *config.AppConfig, userID int64, p *models.Project) error {
	_ = db.ChargeCredits(userID, DeployCost(appCfg), "redeploy", p.Slug, &p.ID)
	return queueDeploy(db, p)
}

// Resync pulls the latest origin code and redeploys. The supervisor first tries
// a deterministic pull+merge; it only spins up the agent if scaffold-relevant
// files changed since the last analyze run.
func Resync(db *database.Service, appCfg *config.AppConfig, userID int64, p *models.Project) error {
	_ = db.UpdateProjectStatus(p.ID, "analyzing", "")
	_ = db.ChargeCredits(userID, DeployCost(appCfg), "redeploy", p.Slug, &p.ID)
	return queueResync(db, p)
}

// SetEnvValue encrypts and upserts a single env var (does not redeploy).
func SetEnvValue(db *database.Service, p *models.Project, key, value string, isSecret bool) error {
	enc, err := crypto.Encrypt(value, secretKey())
	if err != nil {
		return err
	}
	return db.UpsertProjectEnv(&models.ProjectEnv{
		ProjectID: p.ID, Key: strings.TrimSpace(key), Value: enc,
		IsSecret: isSecret, Source: "user",
	})
}

// ProvisionAddon provisions a managed resource in Coolify, injects its
// credentials as encrypted env vars, and records the add-on.
func ProvisionAddon(db *database.Service, appCfg *config.AppConfig, p *models.Project, addonType string) (*models.ProjectAddon, error) {
	cc := coolifyClient(appCfg)
	var (
		resourceUUID string
		conn         map[string]string
		err          error
	)
	switch addonType {
	case "postgres":
		resourceUUID, conn, err = cc.CreatePostgres(p.Slug)
	case "redis":
		resourceUUID, conn, err = cc.CreateRedis(p.Slug)
	default:
		return nil, errUnsupportedAddon
	}
	if err != nil {
		return nil, err
	}

	injectedKeys := make([]string, 0, len(conn))
	for k, v := range conn {
		if enc, encErr := crypto.Encrypt(v, secretKey()); encErr == nil {
			_ = db.UpsertProjectEnv(&models.ProjectEnv{
				ProjectID: p.ID, Key: k, Value: enc, IsSecret: true, Source: "addon",
			})
			injectedKeys = append(injectedKeys, k)
		}
	}
	injectedJSON, _ := json.Marshal(injectedKeys)

	addon := &models.ProjectAddon{
		ProjectID: p.ID, Type: addonType, CoolifyResourceUUID: resourceUUID,
		Status: "ready", InjectedKeys: models.JSONB(injectedJSON),
	}
	if err := db.CreateProjectAddon(addon); err != nil {
		return nil, err
	}
	// No auto-redeploy — the agent will ask the user to confirm before redeploying.
	return addon, nil
}

// ProvisionDatabaseTemplate provisions a native Coolify database for a marketplace
// template with category=="database". Stores connection details as encrypted env vars
// and sets the project live. Intended to be called in a goroutine.
func ProvisionDatabaseTemplate(db *database.Service, appCfg *config.AppConfig, p *models.Project) error {
	cc := coolifyClient(appCfg)

	// NOTE: Supabase is NOT here — it has its own deploy path (DeploySupabase)
	// using the official vendored docker-compose tree, routed earlier in
	// StartTemplateDeploy.
	type dbProvisionFn func(string) (string, map[string]string, error)
	provisioners := map[string]dbProvisionFn{
		"postgres": cc.CreatePostgres,
	}
	provision, ok := provisioners[p.TemplateSlug]
	if !ok {
		err := fmt.Errorf("no database provisioner for template %q", p.TemplateSlug)
		_ = db.UpdateProjectStatus(p.ID, "failed", err.Error())
		return err
	}

	uuid, envs, err := provision(p.Slug)
	if err != nil {
		_ = db.UpdateProjectStatus(p.ID, "failed", "provision failed: "+err.Error())
		return err
	}

	for k, v := range envs {
		if enc, encErr := crypto.Encrypt(v, secretKey()); encErr == nil {
			_ = db.UpsertProjectEnv(&models.ProjectEnv{
				ProjectID: p.ID, Key: k, Value: enc, IsSecret: true, Source: "addon",
			})
		}
	}

	p.CoolifyAppUUID = uuid
	if extURL := envs["DATABASE_EXTERNAL_URL"]; extURL != "" {
		p.FQDN = extURL
	}
	p.Status = "live"
	if err := db.UpdateProject(p); err != nil {
		return fmt.Errorf("update project after provision: %w", err)
	}
	return nil
}

// Destroy deletes the Coolify app and removes the project (cascades env/addons).
func Destroy(db *database.Service, appCfg *config.AppConfig, p *models.Project) error {
	if p.CoolifyAppUUID != "" {
		cc := coolifyClient(appCfg)
		switch p.TemplateSlug {
		case "supabase", "":
			// Supabase now deploys as a docker-compose application (vendored
			// official tree), not a Coolify native service, so it deletes like
			// any other git-compose app.
			if err := cc.DeleteApp(p.CoolifyAppUUID); err != nil {
				log.Printf("[projects] Coolify DeleteApp failed for %s: %v", p.Slug, err)
			}
		default:
			if err := cc.DeleteDatabase(p.CoolifyAppUUID); err != nil {
				log.Printf("[projects] Coolify DeleteDatabase failed for %s: %v", p.Slug, err)
			}
		}
	}
	return db.DeleteProject(p.ID)
}

// AnalyticsCost returns the credit cost for enabling PostHog analytics on a project.
func AnalyticsCost(appCfg *config.AppConfig) int {
	if appCfg.PostHog.AnalyticsCost > 0 {
		return appCfg.PostHog.AnalyticsCost
	}
	return 200
}

// EnableAnalytics connects a project to the shared PostHog project via a stable
// company group and queues an inject_analytics build task so the agent adds the
// PostHog snippet.
func EnableAnalytics(db *database.Service, appCfg *config.AppConfig, userID int64, p *models.Project) error {
	if p.AnalyticsEnabled {
		return fmt.Errorf("analytics already enabled for this project")
	}

	sharedProjectID := sharedPostHogProjectID(appCfg)
	projectAPIKey := sharedPostHogProjectAPIKey(appCfg)
	personalAPIKey := posthogPersonalAPIKey(appCfg)
	if sharedProjectID == "" || projectAPIKey == "" || personalAPIKey == "" {
		return fmt.Errorf("PostHog is not configured on this server (missing POSTHOG_PROJECT_ID, POSTHOG_PROJECT_API_KEY, or POSTHOG_PERSONAL_API_KEY)")
	}

	cost := AnalyticsCost(appCfg)
	if err := db.ChargeCredits(userID, cost, "enable_analytics", p.Slug, &p.ID); err != nil {
		return fmt.Errorf("insufficient credits: %w", err)
	}
	refund := func(reason string) {
		_ = db.AddCredits(userID, cost, "refund", reason+":"+p.Slug, &p.ID)
	}

	groupKey := posthogProjectGroupKey(p)
	envs := []struct {
		key      string
		value    string
		isSecret bool
	}{
		{"POSTHOG_TOKEN", projectAPIKey, true},
		{"POSTHOG_HOST", posthogCaptureHost(appCfg), false},
		{"POSTHOG_GROUP_TYPE", "company", false},
		{"POSTHOG_GROUP_KEY", groupKey, false},
		{"POSTHOG_GROUP_NAME", p.Name, false},
		{"NEXT_PUBLIC_POSTHOG_TOKEN", projectAPIKey, true},
		{"NEXT_PUBLIC_POSTHOG_HOST", posthogCaptureHost(appCfg), false},
		{"NEXT_PUBLIC_POSTHOG_GROUP_TYPE", "company", false},
		{"NEXT_PUBLIC_POSTHOG_GROUP_KEY", groupKey, false},
		{"NEXT_PUBLIC_POSTHOG_GROUP_NAME", p.Name, false},
		{"NUXT_PUBLIC_POSTHOG_TOKEN", projectAPIKey, true},
		{"NUXT_PUBLIC_POSTHOG_HOST", posthogCaptureHost(appCfg), false},
		{"NUXT_PUBLIC_POSTHOG_GROUP_TYPE", "company", false},
		{"NUXT_PUBLIC_POSTHOG_GROUP_KEY", groupKey, false},
		{"NUXT_PUBLIC_POSTHOG_GROUP_NAME", p.Name, false},
	}
	for _, e := range envs {
		if err := SetEnvValue(db, p, e.key, e.value, e.isSecret); err != nil {
			refund("analytics-env-failed")
			return fmt.Errorf("save PostHog env %s: %w", e.key, err)
		}
	}

	p.AnalyticsEnabled = true
	p.PosthogGroupKey = groupKey
	if err := db.UpdateProject(p); err != nil {
		refund("analytics-update-failed")
		return fmt.Errorf("update project analytics metadata: %w", err)
	}

	if err := queueInjectAnalytics(db, p); err != nil {
		log.Printf("[projects] EnableAnalytics: queue inject analytics failed for %s: %v", p.Slug, err)
		return err
	}
	return nil
}

func sharedPostHogProjectID(appCfg *config.AppConfig) string {
	if v := strings.TrimSpace(os.Getenv("POSTHOG_PROJECT_ID")); v != "" {
		return v
	}
	return strings.TrimSpace(appCfg.PostHog.ProjectID)
}

func sharedPostHogProjectAPIKey(appCfg *config.AppConfig) string {
	if v := strings.TrimSpace(os.Getenv("POSTHOG_PROJECT_API_KEY")); v != "" {
		return v
	}
	return strings.TrimSpace(appCfg.PostHog.ProjectAPIKey)
}

func posthogPersonalAPIKey(appCfg *config.AppConfig) string {
	if v := strings.TrimSpace(os.Getenv("POSTHOG_PERSONAL_API_KEY")); v != "" {
		return v
	}
	return strings.TrimSpace(appCfg.PostHog.PersonalAPIKey)
}

func posthogCaptureHost(appCfg *config.AppConfig) string {
	if v := strings.TrimSpace(os.Getenv("POSTHOG_CAPTURE_HOST")); v != "" {
		return v
	}
	if v := strings.TrimSpace(appCfg.PostHog.CaptureHost); v != "" {
		return v
	}
	return "https://eu.i.posthog.com"
}

func posthogProjectGroupKey(p *models.Project) string {
	if p.PosthogGroupKey != "" {
		return p.PosthogGroupKey
	}
	if p.ID > 0 {
		return fmt.Sprintf("project:%d", p.ID)
	}
	return "project:" + p.Slug
}

var errUnsupportedAddon = &addonError{"unsupported add-on type (supported: postgres, redis)"}

type addonError struct{ msg string }

func (e *addonError) Error() string { return e.msg }
