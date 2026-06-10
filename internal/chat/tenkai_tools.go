package chat

import (
	"context"
	"fmt"

	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/projects"
	"founders-toolkit-api/models"

	"github.com/nlpodyssey/openai-agents-go/agents"
)

// Tenkai project tools. The chatbot is the primary surface: the user can import,
// inspect, fix, and manage deployments entirely through chat. Low-risk actions
// (env, add-on, redeploy) happen immediately; destroy requires confirmation.

type ProjectSummary struct {
	Slug   string `json:"slug"`
	Name   string `json:"name"`
	Status string `json:"status"`
	FQDN   string `json:"fqdn,omitempty"`
}

type ProjectStatus struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Status      string `json:"status"`
	FQDN        string `json:"fqdn,omitempty"`
	BuildState  string `json:"build_state,omitempty"`
	DeployState string `json:"deploy_state,omitempty"`
	LastError   string `json:"last_error,omitempty"`
}

type BuildLogs struct {
	Slug     string `json:"slug"`
	Status   string `json:"status"`
	ErrorMsg string `json:"error_msg,omitempty"`
	Progress string `json:"progress,omitempty"` // raw milestone/progress JSON the agent wrote
}

type ActionResult struct {
	Status  string `json:"status"`
	Message string `json:"message"`
	Slug    string `json:"slug,omitempty"`
	FQDN    string `json:"fqdn,omitempty"`
}

// Named arg structs (jsonschema requires named, non-empty structs).

type ImportProjectArgs struct {
	OriginURL string `json:"origin_url"`
	Name      string `json:"name,omitempty"`
}

type ProjectSlugArgs struct {
	Slug string `json:"slug"`
}

type SetEnvArgs struct {
	Slug  string `json:"slug"`
	Key   string `json:"key"`
	Value string `json:"value"`
}

type AddAddonArgs struct {
	Slug string `json:"slug"`
	Type string `json:"type" jsonschema:"enum=postgres,enum=redis"`
}

type DestroyProjectArgs struct {
	Slug    string `json:"slug"`
	Confirm bool   `json:"confirm"`
}

type ScanRepoArgs struct {
	OriginURL string `json:"origin_url"`
}

type SetAutoSyncArgs struct {
	Slug    string `json:"slug"`
	Enabled bool   `json:"enabled"`
}

type DeployMarketplaceArgs struct {
	TemplateSlug string `json:"template_slug"`
}

// loadOwned fetches a project and verifies ownership by the chat user.
func loadOwned(db *database.Service, userID int64, slug string) (models.Project, error) {
	p, err := db.GetProjectBySlugForUser(slug, userID)
	if err != nil {
		return p, fmt.Errorf("project %q not found", slug)
	}
	return p, nil
}

// BuildTenkaiTools returns the project-management tools for the chat agent.
func BuildTenkaiTools(db *database.Service, userID int64, appCfg *config.AppConfig) []agents.Tool {
	return []agents.Tool{
		agents.NewFunctionTool(
			"scan_repo",
			"Check whether a public git URL is reachable, list its branches, and see if the user already has deployments from it. ALWAYS call this before import_project.",
			func(ctx context.Context, args ScanRepoArgs) (projects.RepoScan, error) {
				return projects.ScanRepo(db, userID, args.OriginURL), nil
			},
		),

		agents.NewFunctionTool(
			"list_projects",
			"List the user's Tenkai projects with slug, name, deployment status, and live URL. Call this first when the user refers to 'my app' / 'my project' without a slug.",
			func(ctx context.Context, args struct{}) ([]ProjectSummary, error) {
				ps, err := db.ListProjectsByUser(userID)
				if err != nil {
					return nil, err
				}
				out := make([]ProjectSummary, len(ps))
				for i, p := range ps {
					out[i] = ProjectSummary{Slug: p.Slug, Name: p.Name, Status: p.Status, FQDN: p.FQDN}
				}
				return out, nil
			},
		),

		agents.NewFunctionTool(
			"get_project_status",
			"Get a single project's current status: lifecycle status (importing/analyzing/needs_env/deploying/live/failed), live URL, latest build & deploy task states, and the last error if any.",
			func(ctx context.Context, args ProjectSlugArgs) (ProjectStatus, error) {
				p, err := loadOwned(db, userID, args.Slug)
				if err != nil {
					return ProjectStatus{}, err
				}
				out := ProjectStatus{Slug: p.Slug, Name: p.Name, Status: p.Status, FQDN: p.FQDN, LastError: p.LastError}
				if bt, e := db.GetLatestBuildTaskForProject(p.ID, p.Slug); e == nil {
					out.BuildState = bt.Status
				}
				if dt, e := db.GetLatestDeployTaskForProject(p.ID, p.Slug); e == nil {
					out.DeployState = dt.Status
				}
				return out, nil
			},
		),

		agents.NewFunctionTool(
			"get_build_logs",
			"Get the analyze/build progress for a project — the agent's milestone progress JSON and any error. Use this to answer 'why did my deploy fail' or 'what's happening with my build'.",
			func(ctx context.Context, args ProjectSlugArgs) (BuildLogs, error) {
				p, err := loadOwned(db, userID, args.Slug)
				if err != nil {
					return BuildLogs{}, err
				}
				bt, err := db.GetLatestBuildTaskForProject(p.ID, p.Slug)
				if err != nil {
					return BuildLogs{Slug: p.Slug, Status: "no build yet"}, nil
				}
				return BuildLogs{
					Slug:     p.Slug,
					Status:   bt.Status,
					ErrorMsg: bt.ErrorMsg,
					Progress: string(bt.Progress),
				}, nil
			},
		),

		agents.NewFunctionTool(
			"deploy_from_marketplace",
			"Deploy a one-click marketplace template by its slug (no GitHub URL needed). Use when the user asks to deploy a known app like n8n, Ghost, Postgres, etc. Get the slug from MARKETPLACE TEMPLATES in the system prompt.",
			func(ctx context.Context, args DeployMarketplaceArgs) (ActionResult, error) {
				if args.TemplateSlug == "" {
					return ActionResult{Status: "error", Message: "template_slug is required"}, nil
				}
				p, err := projects.StartTemplateDeploy(db, appCfg, userID, args.TemplateSlug)
				if err != nil {
					return ActionResult{Status: "error", Message: err.Error()}, nil
				}
				return ActionResult{Status: "started", Message: "Deploying " + p.Name + " from the marketplace.", Slug: p.Slug}, nil
			},
		),

		agents.NewFunctionTool(
			"import_project",
			"Import a public GitHub repo and start deploying it. Provide the repo URL (and optionally a name). Returns immediately; the agent dockerizes and deploys in the background. After calling, tell the user it's importing and they can watch progress.",
			func(ctx context.Context, args ImportProjectArgs) (ActionResult, error) {
				if args.OriginURL == "" {
					return ActionResult{Status: "error", Message: "origin_url is required"}, nil
				}
				p, err := projects.StartImport(db, appCfg, userID, args.OriginURL, args.Name)
				if err != nil {
					return ActionResult{Status: "error", Message: err.Error()}, nil
				}
				return ActionResult{Status: "started", Message: "Importing and deploying your project.", Slug: p.Slug}, nil
			},
		),

		agents.NewFunctionTool(
			"set_project_env",
			"Save an environment variable on a project (encrypted at rest). Does NOT redeploy automatically — after saving, ask the user whether to redeploy now using a <confirm> widget, and only call redeploy_project if they say yes.",
			func(ctx context.Context, args SetEnvArgs) (ActionResult, error) {
				p, err := loadOwned(db, userID, args.Slug)
				if err != nil {
					return ActionResult{Status: "error", Message: err.Error()}, nil
				}
				if args.Key == "" {
					return ActionResult{Status: "error", Message: "key is required"}, nil
				}
				if err := projects.SetEnvValue(db, &p, args.Key, args.Value, true); err != nil {
					return ActionResult{Status: "error", Message: err.Error()}, nil
				}
				return ActionResult{Status: "saved", Message: fmt.Sprintf("Saved %s (encrypted). Ask the user if they want to redeploy now.", args.Key), Slug: p.Slug}, nil
			},
		),

		agents.NewFunctionTool(
			"add_addon",
			"Provision a managed add-on (postgres or redis) for a project. Credentials are injected as env vars but NOT deployed automatically — after provisioning, ask the user whether to redeploy now using a <confirm> widget.",
			func(ctx context.Context, args AddAddonArgs) (ActionResult, error) {
				p, err := loadOwned(db, userID, args.Slug)
				if err != nil {
					return ActionResult{Status: "error", Message: err.Error()}, nil
				}
				addon, err := projects.ProvisionAddon(db, appCfg, &p, args.Type)
				if err != nil {
					return ActionResult{Status: "error", Message: err.Error()}, nil
				}
				return ActionResult{Status: "provisioned", Message: fmt.Sprintf("Provisioned %s; credentials saved. Ask the user if they want to redeploy now to wire it in.", addon.Type), Slug: p.Slug}, nil
			},
		),

		agents.NewFunctionTool(
			"redeploy_project",
			"Trigger a redeploy of a project (e.g. after the user changed something or to retry a failed deploy).",
			func(ctx context.Context, args ProjectSlugArgs) (ActionResult, error) {
				p, err := loadOwned(db, userID, args.Slug)
				if err != nil {
					return ActionResult{Status: "error", Message: err.Error()}, nil
				}
				if err := projects.Redeploy(db, appCfg, userID, &p); err != nil {
					return ActionResult{Status: "error", Message: err.Error()}, nil
				}
				return ActionResult{Status: "ok", Message: "Redeploy queued.", Slug: p.Slug}, nil
			},
		),

		agents.NewFunctionTool(
			"resync_project",
			"Pull the latest code from the project's GitHub origin and rebuild + redeploy, preserving the deployment scaffolding. Use when the user has pushed new code.",
			func(ctx context.Context, args ProjectSlugArgs) (ActionResult, error) {
				p, err := loadOwned(db, userID, args.Slug)
				if err != nil {
					return ActionResult{Status: "error", Message: err.Error()}, nil
				}
				if err := projects.Resync(db, appCfg, userID, &p); err != nil {
					return ActionResult{Status: "error", Message: err.Error()}, nil
				}
				return ActionResult{Status: "ok", Message: "Resync queued — pulling latest code and redeploying.", Slug: p.Slug}, nil
			},
		),

		agents.NewFunctionTool(
			"set_auto_sync",
			"Turn auto-deploy on or off for a project. When ON, every push to the project's deployed branch (via the GitHub App) automatically merges and redeploys; each auto-deploy costs credits (see AUTO-DEPLOY in the prompt). Toggling is free. Only works for GitHub-connected repos where the Tenkai GitHub App is installed (private repos). Flip enabled=true to turn on, false to turn off.",
			func(ctx context.Context, args SetAutoSyncArgs) (ActionResult, error) {
				p, err := loadOwned(db, userID, args.Slug)
				if err != nil {
					return ActionResult{Status: "error", Message: err.Error()}, nil
				}
				if args.Enabled && p.GithubInstallationID == 0 {
					return ActionResult{Status: "error", Message: "Auto-deploy needs the Tenkai GitHub App installed on this repo (private GitHub repos). For public-URL imports, use resync to pull new commits.", Slug: p.Slug}, nil
				}
				if p.AutoSyncEnabled == args.Enabled {
					state := "off"
					if args.Enabled {
						state = "on"
					}
					return ActionResult{Status: "ok", Message: "Auto-deploy is already " + state + " for this project.", Slug: p.Slug}, nil
				}
				p.AutoSyncEnabled = args.Enabled
				if err := db.UpdateProject(&p); err != nil {
					return ActionResult{Status: "error", Message: err.Error()}, nil
				}
				if args.Enabled {
					return ActionResult{Status: "ok", Message: fmt.Sprintf("Auto-deploy is ON. Every push to %s will redeploy automatically (each auto-deploy costs %d credits).", p.DefaultBranch, projects.AutoSyncCost(appCfg)), Slug: p.Slug}, nil
				}
				return ActionResult{Status: "ok", Message: "Auto-deploy is OFF. Pushes won't redeploy until you turn it back on or resync manually.", Slug: p.Slug}, nil
			},
		),

		agents.NewFunctionTool(
			"enable_analytics",
			"Enable PostHog analytics for a project (costs 200 credits, one-time). This connects the app to the shared PostHog project, injects the tracking snippet into the app code, and redeploys. ALWAYS show the credit cost and ask for confirmation before calling this — use a <confirm> widget.",
			func(ctx context.Context, args ProjectSlugArgs) (ActionResult, error) {
				p, err := loadOwned(db, userID, args.Slug)
				if err != nil {
					return ActionResult{Status: "error", Message: err.Error()}, nil
				}
				if p.Source == "marketplace" {
					return ActionResult{Status: "error", Message: "Analytics cannot be enabled for Marketplace templates — these are pre-built apps you don't own the source for."}, nil
				}
				if p.AnalyticsEnabled {
					return ActionResult{Status: "already_enabled", Message: "Analytics are already enabled for this project. Check the ANALYTICS tab in the project panel.", Slug: p.Slug}, nil
				}
				if err := projects.EnableAnalytics(db, appCfg, userID, &p); err != nil {
					return ActionResult{Status: "error", Message: err.Error()}, nil
				}
				return ActionResult{Status: "ok", Message: "Analytics enabled — the agent is injecting PostHog into your code and will redeploy. You'll see data in the ANALYTICS tab once live.", Slug: p.Slug}, nil
			},
		),

		agents.NewFunctionTool(
			"destroy_project",
			"DESTRUCTIVE: permanently delete a project, its Coolify app, and all add-ons. You MUST first call this with confirm=false to get the plan, present it to the user, and only call again with confirm=true after the user explicitly confirms.",
			func(ctx context.Context, args DestroyProjectArgs) (ActionResult, error) {
				p, err := loadOwned(db, userID, args.Slug)
				if err != nil {
					return ActionResult{Status: "error", Message: err.Error()}, nil
				}
				if !args.Confirm {
					return ActionResult{
						Status:  "confirm_required",
						Message: fmt.Sprintf("This will PERMANENTLY delete project %q (%s), its live deployment at %s, and all add-ons/databases. This cannot be undone. Ask the user to confirm, then call destroy_project again with confirm=true.", p.Name, p.Slug, p.FQDN),
						Slug:    p.Slug,
					}, nil
				}
				if err := projects.Destroy(db, appCfg, &p); err != nil {
					return ActionResult{Status: "error", Message: err.Error()}, nil
				}
				return ActionResult{Status: "destroyed", Message: fmt.Sprintf("Project %q has been permanently deleted.", p.Slug), Slug: p.Slug}, nil
			},
		),
	}
}
