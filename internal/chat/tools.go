package chat

import (
	"context"
	_ "embed"
	"fmt"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/landing"
	"founders-toolkit-api/internal/social"
	"time"

	"github.com/nlpodyssey/openai-agents-go/agents"
)

// navigateFnKey is the context key for the navigate callback.
type navigateFnKey struct{}

// Lightweight response types — omit large fields (HTML, base64) from what the LLM sees.

type CompanyInfo struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	Type           string `json:"type"`
	LogoURL        string `json:"logo_url"`
	LandingPageURL string `json:"landing_page_url"`
}

type LandingPageInfo struct {
	ID          int64      `json:"id"`
	Status      string     `json:"status"`
	Published   bool       `json:"published"`
	Slug        string     `json:"slug"`
	PublishedAt *time.Time `json:"published_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

type WaitingListInfo struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	Name      *string   `json:"name"`
	Message   *string   `json:"message"`
	CreatedAt time.Time `json:"created_at"`
}

type SocialPostInfo struct {
	ID        int64     `json:"id"`
	Platform  string    `json:"platform"`
	Title     string    `json:"title"`
	Caption   string    `json:"caption"`
	Status    string    `json:"status"`
	ImageURL  string    `json:"image_url"`
	CreatedAt time.Time `json:"created_at"`
}

type AgentInfo struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Status      string `json:"status"`
}

type BrandingInfo struct {
	CompanyName    string   `json:"company_name"`
	CompanyIdea    string   `json:"company_idea"`
	BrandVibe      string   `json:"brand_vibe"`
	SelectedColors []string `json:"selected_colors"`
	BrandingDoc    string   `json:"branding_doc"`
	DesignDoc      string   `json:"design_doc"`
	PreferenceDoc  string   `json:"preference_doc"`
}

type ActionInfo struct {
	ID         int64     `json:"id"`
	Operation  string    `json:"operation"`
	CreditCost int       `json:"credit_cost"`
	CreatedAt  time.Time `json:"created_at"`
}

type PlanInfo struct {
	ID        int64     `json:"id"`
	Type      string    `json:"type"`
	Plan      string    `json:"plan"`
	CreatedAt time.Time `json:"created_at"`
}

type ScheduleInfo struct {
	ID         int64      `json:"id"`
	AgentName  string     `json:"agent_name"`
	Status     string     `json:"status"`
	RunsPerDay int        `json:"runs_per_day"`
	NextRunAt  time.Time  `json:"next_run_at"`
	LastRunAt  *time.Time `json:"last_run_at"`
	LastStatus *string    `json:"last_status"`
}

type CreditInfo struct {
	Credits int64 `json:"credits"`
}

type GenerateResult struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

type UpdateScheduleResult struct {
	Status     string `json:"status"`
	AgentName  string `json:"agent_name"`
	RunsPerDay int    `json:"runs_per_day,omitempty"`
}

type NavigateResult struct {
	Route  string `json:"route"`
	PageID string `json:"page_id"`
}

// Named arg types — required because invopop/jsonschema panics on anonymous non-empty structs.

type NavigateArgs struct {
	PageID string `json:"page_id" jsonschema:"enum=workspace,enum=dashboard,enum=billing,enum=landing_pages,enum=waiting_list,enum=docs,enum=docs_branding,enum=docs_design,enum=docs_preferences,enum=companies"`
}

type GenerateLandingPageArgs struct {
	Idea string `json:"idea"`
}

type GenerateSocialPostArgs struct {
	Platform string `json:"platform" jsonschema:"enum=linkedin,enum=twitter,enum=instagram"`
}

type UpdateScheduleArgs struct {
	AgentName  string `json:"agent_name"`
	Action     string `json:"action" jsonschema:"enum=pause,enum=resume,enum=set_frequency"`
	RunsPerDay int    `json:"runs_per_day"`
}

func BuildChatTools(db *database.Service, userID, companyID int64, agentCfg *config.AgentsConfig, appCfg *config.AppConfig) []agents.Tool {
	cid := fmt.Sprintf("%d", companyID)

	return []agents.Tool{
		agents.NewFunctionTool(
			"get_company_info",
			"Get company details: name, description, type, logo URL",
			func(ctx context.Context, args struct{}) (CompanyInfo, error) {
				c, err := db.GetCompanyByID(cid, userID)
				if err != nil {
					return CompanyInfo{}, err
				}
				return CompanyInfo{
					ID: c.ID, Name: c.Name, Description: c.Description,
					Type: c.Type, LogoURL: c.LogoURL, LandingPageURL: c.LandingPageURL,
				}, nil
			},
		),

		agents.NewFunctionTool(
			"get_landing_pages",
			"List all landing pages with their status (ongoing/completed/failed), published state, and slug",
			func(ctx context.Context, args struct{}) ([]LandingPageInfo, error) {
				pages, err := db.GetLandingPagesByCompany(cid, userID)
				if err != nil {
					return nil, err
				}
				result := make([]LandingPageInfo, len(pages))
				for i, p := range pages {
					result[i] = LandingPageInfo{
						ID: p.ID, Status: p.Status, Published: p.Published,
						Slug: p.Slug, PublishedAt: p.PublishedAt, CreatedAt: p.CreatedAt,
					}
				}
				return result, nil
			},
		),

		agents.NewFunctionTool(
			"get_waiting_list",
			"Get people who signed up via the waiting list form on landing pages",
			func(ctx context.Context, args struct{}) ([]WaitingListInfo, error) {
				entries, err := db.GetWaitingListByCompany(cid, userID)
				if err != nil {
					return nil, err
				}
				result := make([]WaitingListInfo, len(entries))
				for i, e := range entries {
					result[i] = WaitingListInfo{
						ID: e.ID, Email: e.Email, Name: e.Name,
						Message: e.Message, CreatedAt: e.CreatedAt,
					}
				}
				return result, nil
			},
		),

		agents.NewFunctionTool(
			"get_social_media_posts",
			"List social media posts with title, caption, platform, status, and image URL",
			func(ctx context.Context, args struct{}) ([]SocialPostInfo, error) {
				posts, err := db.GetSocialMediaPostsByCompany(cid, userID)
				if err != nil {
					return nil, err
				}
				result := make([]SocialPostInfo, len(posts))
				for i, p := range posts {
					result[i] = SocialPostInfo{
						ID: p.ID, Platform: p.Platform, Title: p.Title,
						Caption: p.Caption, Status: p.Status, ImageURL: p.ImageURL,
						CreatedAt: p.CreatedAt,
					}
				}
				return result, nil
			},
		),

		agents.NewFunctionTool(
			"get_company_agents",
			"List all agents in the company with their name, title, and status (active/sleeping/deactive)",
			func(ctx context.Context, args struct{}) ([]AgentInfo, error) {
				agents, err := db.GetCompanyAgentsByCompanyID(cid, userID)
				if err != nil {
					return nil, err
				}
				result := make([]AgentInfo, len(agents))
				for i, a := range agents {
					result[i] = AgentInfo{
						ID: a.ID, Name: a.Name, Title: a.Title,
						Description: a.Description, Status: a.Status,
					}
				}
				return result, nil
			},
		),

		agents.NewFunctionTool(
			"get_branding_info",
			"Get branding details: brand vibe, colors, branding document, design document, and preference document",
			func(ctx context.Context, args struct{}) (BrandingInfo, error) {
				doc, err := db.GetCompanyDoc(cid, userID)
				if err != nil {
					return BrandingInfo{}, err
				}
				return BrandingInfo{
					CompanyName: doc.CompanyName, CompanyIdea: doc.CompanyIdea,
					BrandVibe: doc.BrandVibe, SelectedColors: []string(doc.SelectedColors),
					BrandingDoc: doc.BrandingDoc, DesignDoc: doc.DesignDoc,
					PreferenceDoc: doc.PreferenceDoc,
				}, nil
			},
		),

		agents.NewFunctionTool(
			"get_recent_actions",
			"Get the most recent actions taken by agents (operation, credit cost, timestamp). Returns the last 20 actions.",
			func(ctx context.Context, args struct{}) ([]ActionInfo, error) {
				actions, err := db.GetAgentActionsByCompany(cid, userID, 20)
				if err != nil {
					return nil, err
				}
				result := make([]ActionInfo, len(actions))
				for i, a := range actions {
					result[i] = ActionInfo{
						ID: a.ID, Operation: a.Operation,
						CreditCost: a.CreditCost, CreatedAt: a.CreatedAt,
					}
				}
				return result, nil
			},
		),

		agents.NewFunctionTool(
			"get_agent_plans",
			"Get generated plans (landing_page or social_media) for this company",
			func(ctx context.Context, args struct{}) ([]PlanInfo, error) {
				var plans []PlanInfo
				for _, planType := range []string{"landing_page", "social_media"} {
					plan, err := db.GetAgentPlan(cid, userID, planType)
					if err != nil {
						continue
					}
					plans = append(plans, PlanInfo{
						ID: plan.ID, Type: plan.Type,
						Plan: plan.Plan, CreatedAt: plan.CreatedAt,
					})
				}
				return plans, nil
			},
		),

		agents.NewFunctionTool(
			"get_schedules",
			"List all scheduled jobs for the company with agent name, status, frequency, and next/last run times",
			func(ctx context.Context, args struct{}) ([]ScheduleInfo, error) {
				jobs, err := db.GetScheduledJobsByCompany(cid, userID)
				if err != nil {
					return nil, err
				}
				result := make([]ScheduleInfo, len(jobs))
				for i, j := range jobs {
					result[i] = ScheduleInfo{
						ID: j.ID, AgentName: j.AgentName, Status: j.Status,
						RunsPerDay: j.RunsPerDay, NextRunAt: j.NextRunAt,
						LastRunAt: j.LastRunAt, LastStatus: j.LastStatus,
					}
				}
				return result, nil
			},
		),

		agents.NewFunctionTool(
			"get_credits",
			"Get the user's current credit balance",
			func(ctx context.Context, args struct{}) (CreditInfo, error) {
				user, err := db.FindUserById(fmt.Sprintf("%d", userID))
				if err != nil {
					return CreditInfo{}, err
				}
				return CreditInfo{Credits: user.Credits}, nil
			},
		),

		agents.NewFunctionTool(
			"generate_landing_page",
			"Kick off a new landing page generation for the company. Provide an optional idea or instruction to guide the design. Returns immediately — generation runs in the background (takes a few minutes). After calling this, navigate to landing_pages so the user can track progress.",
			func(ctx context.Context, args GenerateLandingPageArgs) (GenerateResult, error) {
				go landing.RunLandingPageGeneration(db, agentCfg, userID, companyID, args.Idea)
				return GenerateResult{
					Status:  "started",
					Message: "Landing page generation started in the background.",
				}, nil
			},
		),

		agents.NewFunctionTool(
			"generate_social_post",
			"Kick off a new social media post generation for the company. Optional platform — defaults to linkedin. Returns immediately — generation runs in the background. After calling this, navigate to landing_pages so the user can see the post.",
			func(ctx context.Context, args GenerateSocialPostArgs) (GenerateResult, error) {
				go social.RunSocialPostGeneration(db, agentCfg, appCfg, userID, companyID, args.Platform)
				return GenerateResult{
					Status:  "started",
					Message: "Social post generation started in the background.",
				}, nil
			},
		),

		agents.NewFunctionTool(
			"update_agent_schedule",
			"Change an agent's schedule. action: pause | resume | set_frequency. agent_name must exactly match an existing scheduled agent. runs_per_day is used for resume and set_frequency — set to 0 to keep current frequency.",
			func(ctx context.Context, args UpdateScheduleArgs) (UpdateScheduleResult, error) {
				jobs, err := db.GetScheduledJobsByCompany(cid, userID)
				if err != nil {
					return UpdateScheduleResult{}, fmt.Errorf("failed to fetch schedules: %w", err)
				}

				var jobID int64
				var currentStatus string
				var currentRPD int
				found := false
				for _, j := range jobs {
					if j.AgentName == args.AgentName {
						jobID = j.ID
						currentStatus = j.Status
						currentRPD = j.RunsPerDay
						found = true
						break
					}
				}
				if !found {
					return UpdateScheduleResult{}, fmt.Errorf("no schedule found for agent %q", args.AgentName)
				}

				updates := map[string]any{}

				switch args.Action {
				case "pause":
					if currentStatus != "active" {
						return UpdateScheduleResult{}, fmt.Errorf("agent schedule is not active (current status: %s)", currentStatus)
					}
					updates["status"] = "paused"

				case "resume":
					if currentStatus != "paused" && currentStatus != "paused_no_credits" {
						return UpdateScheduleResult{}, fmt.Errorf("agent schedule is not paused (current status: %s)", currentStatus)
					}
					rpd := currentRPD
					if args.RunsPerDay > 0 {
						rpd = args.RunsPerDay
						updates["runs_per_day"] = rpd
					}
					updates["status"] = "active"
					updates["next_run_at"] = computeNextRun(rpd)

				case "set_frequency":
					if args.RunsPerDay <= 0 {
						return UpdateScheduleResult{}, fmt.Errorf("runs_per_day must be > 0 for set_frequency")
					}
					updates["runs_per_day"] = args.RunsPerDay
					updates["next_run_at"] = computeNextRun(args.RunsPerDay)

				default:
					return UpdateScheduleResult{}, fmt.Errorf("unknown action %q — use pause, resume, or set_frequency", args.Action)
				}

				if err := db.UpdateScheduledJob(jobID, updates); err != nil {
					return UpdateScheduleResult{}, fmt.Errorf("failed to update schedule: %w", err)
				}

				rpd := currentRPD
				if args.RunsPerDay > 0 {
					rpd = args.RunsPerDay
				}
				return UpdateScheduleResult{
					Status:     args.Action + "d",
					AgentName:  args.AgentName,
					RunsPerDay: rpd,
				}, nil
			},
		),

		agents.NewFunctionTool(
			"navigate_to_page",
			"Navigate the user's browser to a specific page. Only use when the user explicitly asks, or right after completing an action where going there is the obvious next step. Available page IDs: workspace, dashboard, billing, landing_pages, waiting_list, docs, docs_branding, docs_design, docs_preferences, companies",
			func(ctx context.Context, args NavigateArgs) (NavigateResult, error) {
				route, ok := config.PageRoutes()[args.PageID]
				if !ok {
					return NavigateResult{}, fmt.Errorf("unknown page_id %q", args.PageID)
				}
				if fn, ok := ctx.Value(navigateFnKey{}).(func(string)); ok {
					fn(route)
				}
				return NavigateResult{Route: route, PageID: args.PageID}, nil
			},
		),
	}
}

// computeNextRun returns the next run time given a runs-per-day frequency.
// Duplicated here to avoid importing the schedule package (circular dep).
func computeNextRun(runsPerDay int) time.Time {
	if runsPerDay <= 0 {
		runsPerDay = 1
	}
	interval := 24 * time.Hour / time.Duration(runsPerDay)
	return time.Now().Add(interval)
}
