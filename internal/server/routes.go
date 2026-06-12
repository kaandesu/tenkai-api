package server

import (
	"founders-toolkit-api/internal/actions"
	"founders-toolkit-api/internal/admin"
	"founders-toolkit-api/internal/agents"
	"founders-toolkit-api/internal/auth"
	"founders-toolkit-api/internal/billing"
	"founders-toolkit-api/internal/build"
	"founders-toolkit-api/internal/campaigns"
	"founders-toolkit-api/internal/chat"
	"founders-toolkit-api/internal/companies"
	"founders-toolkit-api/internal/credits"
	"founders-toolkit-api/internal/deploy"
	"founders-toolkit-api/internal/landing"
	"founders-toolkit-api/internal/marketplace"
	"founders-toolkit-api/internal/projects"
	"founders-toolkit-api/internal/referral"
	"founders-toolkit-api/internal/schedule"
	"founders-toolkit-api/internal/social"
	"founders-toolkit-api/internal/users"
	"founders-toolkit-api/internal/waitinglist"
	"net/http"
	"os"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

var allowedOrigins = []string{
	"https://kampai.dev",
	"https://agentcompany.cloud",
	"http://agentcompany.cloud",
	"https://tenkai.kampai.dev",
	"https://tenkai-api.kampai.dev",
}

func (s *Server) setupMiddlewares() {
	origins := allowedOrigins

	if os.Getenv("APP_ENV") == "development" {
		origins = []string{"*"}
	}

	s.router.Use(cors.New(cors.Config{
		AllowOrigins:     origins,
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS", "PATCH", "*"},
		AllowHeaders:     []string{"Authorization", "Content-Type", "*"},
		AllowCredentials: true,
	}))
}

func (s *Server) registerRoutes() {
	// Subdomain-based landing page serving — must come first
	s.router.Use(landing.ServePageFromSubdomain(s.db))

	s.router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	// Public — serve published landing pages
	s.router.GET("/p/:slug", landing.ServePage(s.db))

	// Public — no auth required (called from generated landing pages)
	publicGroup := s.router.Group("/public")
	{
		publicGroup.POST("/waiting-list", waitinglist.Submit(s.db))
		publicGroup.POST("/kampai-waiting-list", waitinglist.KampaiListSubmit(s.db))
		publicGroup.GET("/social", campaigns.ListPublicArtifacts(s.db))
		publicGroup.GET("/marketplace", projects.PublicMarketplace(s.db, s.appCfg))
	}

	// WebSocket chat — auth handled inside the handler via query param
	s.router.GET("/ws/chat", chat.HandleWebSocket(s.db, s.agentCfg, s.appCfg))
	// Tenkai project-scoped agent socket (project_slug in init; "" = General thread)
	s.router.GET("/ws/agent", chat.HandleTenkaiWebSocket(s.db, s.appCfg))

	// Stripe webhook — public, signature-verified inside the handler
	s.router.POST("/billing/webhook", billing.Webhook(s.db, s.appCfg))

	// DEBUG ONLY — remove before deploying to production
	s.router.GET("/debug/run-prompt", landing.DoNotUseOnlyForDebug(s.db))
	s.router.GET("/debug/bucket-check", BucketCheck())

	authGroup := s.router.Group("/auth")
	{
		authGroup.GET("/providers", auth.GetProviders(s.db, s.authCfg))
		authGroup.POST("/signup", auth.SignUp(s.db, s.agentCfg, s.appCfg))
		authGroup.POST("/login", auth.Login(s.db, s.appCfg))
		authGroup.POST("/logout", auth.Logout)
		authGroup.POST("/refresh", auth.RefreshAccessToken(s.db, s.appCfg))
		authGroup.POST("/change-password", auth.AuthenticateUser(s.db), auth.ChangePassword(s.db))
		authGroup.GET("/google/redirect", auth.GoogleRedirect(s.db, s.authCfg, s.appCfg))
		authGroup.GET("/google/callback", auth.GoogleCallback(s.db, s.appCfg, s.authCfg))
	}

	agentGroup := s.router.Group("/agents")
	agentGroup.Use(auth.AuthenticateUser(s.db))
	{
		agentGroup.POST("", agents.CreateAgent(s.db))
		agentGroup.GET("", agents.GetAgents(s.db))
		agentGroup.GET("/:id", agents.GetAgent(s.db))
		agentGroup.PATCH("/:id", agents.EditAgent(s.db))
		agentGroup.DELETE("/:id", agents.DeleteAgent(s.db))
	}

	companyGroup := s.router.Group("/companies")
	companyGroup.Use(auth.AuthenticateUser(s.db))
	{
		companyGroup.POST("", companies.CreateCompany(s.db, s.agentCfg, s.appCfg))
		companyGroup.GET("", companies.GetCompanies(s.db))
		companyGroup.GET("/mine", companies.GetMyCompany(s.db))
		companyGroup.GET("/:id", companies.GetCompany(s.db))
		companyGroup.PATCH("/:id", companies.EditCompany(s.db))
		companyGroup.DELETE("/:id", companies.DeleteCompany(s.db))
		companyGroup.GET("/:id/agents", companies.GetCompanyAgents(s.db))
		companyGroup.PATCH("/:id/agents/:agentId", companies.UpdateCompanyAgentStatus(s.db))
		companyGroup.GET("/:id/agents/:agentId/tasks", companies.GetAgentTasks(s.db))
		companyGroup.POST("/:id/agents/:agentId/tasks", companies.CreateAgentTask(s.db))
		companyGroup.POST("/:id/generate", credits.Require(s.db, s.agentCfg, "Developer Agent"), landing.GenerateLandingPage(s.db, s.agentCfg))
		companyGroup.GET("/:id/landing-page", landing.GetLatestLandingPage(s.db))
		companyGroup.GET("/:id/landing-pages", landing.ListLandingPages(s.db))
		companyGroup.GET("/:id/landing-pages/:pageId", landing.GetLandingPage(s.db))
		companyGroup.PATCH("/:id/landing-pages/:pageId/publish", landing.SetPublished(s.db))
		companyGroup.POST("/:id/docs", companies.CreateCompanyDocs(s.db))
		companyGroup.GET("/:id/docs", companies.GetCompanyDocs(s.db))
		companyGroup.GET("/:id/docs/idea-json", companies.GetIdeaJSON(s.db))
		companyGroup.PATCH("/:id/docs/branding", companies.UpdateBrandingDoc(s.db))
		companyGroup.POST("/:id/docs/branding/apply", companies.ApplyBrandingDoc(s.db))
		companyGroup.PATCH("/:id/docs/design", companies.UpdateDesignDoc(s.db))
		companyGroup.PATCH("/:id/docs/preference", companies.UpdatePreferenceDoc(s.db))
		companyGroup.PATCH("/:id/docs/setup-step", companies.UpdateSetupStep(s.db))
		companyGroup.DELETE("/:id/chat", chat.ClearChatMessages(s.db))
		companyGroup.GET("/:id/waiting-list", waitinglist.List(s.db))
		companyGroup.POST("/:id/social-media/:media/generate", credits.Require(s.db, s.agentCfg, "Social Media Agent"), social.GenerateSocialMediaPost(s.db, s.agentCfg, s.appCfg))
		companyGroup.GET("/:id/social-media/:media", social.ListPlatformPosts(s.db))
		companyGroup.GET("/:id/social-media/:media/:postId", social.GetPlatformPost(s.db))
		companyGroup.POST("/:id/campaigns", campaigns.CreateCampaign(s.db))
		companyGroup.GET("/:id/campaigns", campaigns.ListCampaigns(s.db))
		companyGroup.POST("/:id/campaigns/ai-brief", campaigns.GenerateBrief(s.db))
		companyGroup.PATCH("/:id/campaigns/:campaignId", campaigns.UpdateCampaign(s.db))
		companyGroup.DELETE("/:id/campaigns/:campaignId", campaigns.DeleteCampaign(s.db))
		companyGroup.POST("/:id/campaigns/:campaignId/generate", credits.Require(s.db, s.agentCfg, "Social Media Agent"), campaigns.GenerateCampaign(s.db, s.agentCfg, s.appCfg))
		companyGroup.GET("/:id/artifacts", campaigns.ListArtifacts(s.db))
		companyGroup.PATCH("/:id/artifacts/:artifactId/publish", campaigns.MarkArtifactPublished(s.db))
		companyGroup.POST("/:id/schedule", schedule.EnableSchedule(s.db, s.agentCfg))
		companyGroup.GET("/:id/schedule", schedule.ListSchedules(s.db))
		companyGroup.PATCH("/:id/schedule/:agentName", schedule.UpdateSchedule(s.db, s.agentCfg))
		companyGroup.DELETE("/:id/schedule/:agentName", schedule.DisableSchedule(s.db))
		companyGroup.POST("/:id/next-features", companies.SubmitNextFeatures(s.db))

		// Build pipeline — :id here is the company slug
		companyGroup.POST("/:id/build", build.TriggerBuild(s.db, s.appCfg, s.agentCfg))
		companyGroup.PUT("/:id/build/revision", build.SetRevision(s.db, s.appCfg))
		companyGroup.PATCH("/:id/idea", build.UpdateIdea(s.db, s.appCfg))
		companyGroup.GET("/:id/build/status", build.GetBuildStatus(s.db))
		companyGroup.GET("/:id/build/history", build.GetBuildHistory(s.db))
		companyGroup.GET("/:id/build/issues", build.ListBuildIssues(s.db, s.appCfg))
		companyGroup.POST("/:id/build/issues/:issueId/respond", build.RespondToIssue(s.db, s.appCfg))

		// Deploy pipeline — :id here is the company slug
		companyGroup.POST("/:id/deploy", deploy.TriggerDeploy(s.db))
		companyGroup.GET("/:id/deploy/status", deploy.GetDeployStatus(s.db))
		companyGroup.POST("/:id/deploy/cancel", deploy.CancelDeploy(s.db, s.appCfg.Deployer.CoolifyURL, os.Getenv("COOLIFY_TOKEN")))
		companyGroup.GET("/:id/deploy/tasks", deploy.ListDeployTasks(s.db))
		companyGroup.DELETE("/:id/deploy", deploy.DeleteDeploy(s.db, s.appCfg.Deployer.CoolifyURL, os.Getenv("COOLIFY_TOKEN")))
	}

	// GitHub App: connect installations + list private repos. The callback is
	// called by GitHub (no AuthenticateUser) and verified via the signed state.
	s.router.GET("/github/callback", projects.GithubCallback(s.db))
	// Push webhook: GitHub-called (no AuthenticateUser), verified via the App
	// webhook secret. Auto-redeploys opted-in projects on push to their branch.
	s.router.POST("/github/webhook", projects.GithubWebhook(s.db, s.appCfg))
	githubGroup := s.router.Group("/github")
	githubGroup.Use(auth.AuthenticateUser(s.db))
	{
		githubGroup.GET("/install", projects.GithubInstallURL())
		githubGroup.GET("/installations", projects.ListGithubInstallations(s.db))
		githubGroup.GET("/repos", projects.ListGithubRepos(s.db))
	}

	// VibeCloud projects: import a repo, analyze/dockerize, deploy, manage env + add-ons.
	projectGroup := s.router.Group("/projects")
	projectGroup.Use(auth.AuthenticateUser(s.db))
	{
		// Credit gate is enforced inside the handler (public import + deploy charge);
		// connecting a private repo as a draft is free.
		projectGroup.POST("", projects.ImportProject(s.db, s.appCfg))
		projectGroup.GET("", projects.ListProjects(s.db))

		// Drag-and-drop upload: create a project from dropped files. Registered
		// before /:slug so "upload" is not parsed as a project slug.
		projectGroup.POST("/upload", projects.UploadProject(s.db, s.appCfg))

		// Marketplace must be registered before /:slug so "templates" is not
		// interpreted as a project slug by Gin's wildcard route.
		projectGroup.GET("/templates", projects.ListTemplates(s.db, s.appCfg))
		projectGroup.POST("/templates/:templateSlug", projects.RequireTemplateCredits(s.db, s.appCfg), projects.DeployTemplate(s.db, s.appCfg))

		projectGroup.GET("/:slug", projects.GetProject(s.db))
		projectGroup.POST("/:slug/deploy-draft", projects.DeployDraftProject(s.db, s.appCfg))
		projectGroup.POST("/:slug/redeploy", projects.RequireCredits(s.db, s.appCfg), projects.RedeployProject(s.db, s.appCfg))
		projectGroup.POST("/:slug/resync", projects.RequireCredits(s.db, s.appCfg), projects.ResyncProject(s.db, s.appCfg))
		// Auto-sync toggle is free (no credit gate); push-triggered syncs are free.
		projectGroup.PUT("/:slug/auto-sync", projects.SetAutoSync(s.db))
		projectGroup.DELETE("/:slug", projects.DeleteProject(s.db, s.appCfg))

		// Stats + logs (analytics/monitoring) + lifecycle
		projectGroup.GET("/:slug/stats", projects.GetProjectStats(s.db))
		projectGroup.GET("/:slug/deploys", projects.GetDeployHistory(s.db))
		projectGroup.GET("/:slug/logs", projects.GetProjectLogs(s.db, s.appCfg))
		projectGroup.POST("/:slug/start", projects.LifecycleAction(s.db, s.appCfg, "start"))
		projectGroup.POST("/:slug/stop", projects.LifecycleAction(s.db, s.appCfg, "stop"))
		projectGroup.POST("/:slug/restart", projects.LifecycleAction(s.db, s.appCfg, "restart"))
		// Apply-env: redeploy with current env (user-initiated, charges credits)
		projectGroup.POST("/:slug/apply-env", projects.RequireCredits(s.db, s.appCfg), projects.ApplyEnv(s.db, s.appCfg))

		// Env + add-ons are FREE (no credit gate).
		projectGroup.GET("/:slug/env", projects.GetEnvs(s.db, s.appCfg))
		projectGroup.PUT("/:slug/env", projects.SetEnv(s.db))
		projectGroup.DELETE("/:slug/env/:key", projects.DeleteEnv(s.db))
		projectGroup.GET("/:slug/addons", projects.ListAddons(s.db))
		projectGroup.POST("/:slug/addons", projects.AddAddon(s.db, s.appCfg))

		// Analytics: PostHog per-project setup + query proxy.
		projectGroup.POST("/:slug/analytics/enable", projects.RequireAnalyticsCost(s.db, s.appCfg), projects.EnableAnalyticsHandler(s.db, s.appCfg))
		projectGroup.GET("/:slug/analytics", projects.GetAnalyticsHandler(s.db, s.appCfg))

		projectGroup.GET("/:slug/connection", projects.GetConnectionInfo(s.db))
	}

	// "My Server": live Docker resource usage across the user's own deployments.
	serverGroup := s.router.Group("/server")
	serverGroup.Use(auth.AuthenticateUser(s.db))
	{
		serverGroup.GET("/usage", projects.GetServerUsage(s.db, s.appCfg))
	}

	// Tenkai agent threads + billing
	agentGrp := s.router.Group("/agent")
	agentGrp.Use(auth.AuthenticateUser(s.db))
	{
		agentGrp.DELETE("/messages", chat.ClearTenkaiThread(s.db))
	}
	billingGroup := s.router.Group("/billing")
	billingGroup.Use(auth.AuthenticateUser(s.db))
	{
		billingGroup.GET("/packs", billing.ListPacks(s.appCfg))
		billingGroup.POST("/checkout", billing.Checkout(s.db, s.appCfg))
		billingGroup.GET("/me", billing.GetBilling(s.db))
		billingGroup.GET("/transactions", billing.GetTransactions(s.db))
	}

	referralGroup := s.router.Group("/referral")
	referralGroup.Use(auth.AuthenticateUser(s.db))
	{
		referralGroup.POST("", referral.GetOrCreate(s.db))
		referralGroup.GET("/me", referral.GetMe(s.db))
	}

	userGroup := s.router.Group("/users")
	userGroup.Use(auth.AuthenticateUser(s.db))
	{
		userGroup.GET("/me", users.GetMe(s.db))
		userGroup.GET("/me/credits", users.GetUserCredits(s.db))
		userGroup.GET("/me/credit-summary", actions.GetCreditSummary(s.db))
		userGroup.POST("/me/top-up", credits.SaveTopUpRequest(s.db))
		userGroup.POST("/me/invest", users.ClaimInvestment(s.db))
		userGroup.POST("/me/onboard", auth.Onboard(s.db, s.appCfg, s.agentCfg))
	}

	internalGroup := s.router.Group("/internal")
	internalGroup.Use(schedule.InternalAuth())
	{
		internalGroup.POST("/schedule/run", schedule.RunJob(s.db, s.agentCfg, s.appCfg))
	}

	actionGroup := s.router.Group("/actions")
	actionGroup.Use(auth.AuthenticateUser(s.db))
	{
		actionGroup.GET("", actions.GetAllActions(s.db))
		actionGroup.GET("/paginated", actions.GetActionsPaginated(s.db))
	}

	marketplaceGroup := s.router.Group("/marketplace")
	marketplaceGroup.Use(auth.AuthenticateUser(s.db))
	{
		marketplaceGroup.GET("", marketplace.ListAgents(s.db, s.agentCfg))
		marketplaceGroup.POST("/:agentId/hire", marketplace.HireAgent(s.db, s.agentCfg))
	}

	adminGroup := s.router.Group("/admin")
	adminGroup.Use(auth.AuthenticateUser(s.db))
	adminGroup.Use(admin.RequireAdmin())
	{
		adminGroup.GET("/users", admin.ListUsers(s.db))
		adminGroup.GET("/users/:id", admin.GetUser(s.db))
		adminGroup.DELETE("/users/:id", admin.DeleteUser(s.db))
		adminGroup.PATCH("/users/:id/credits", admin.UpdateUserCredits(s.db))
		adminGroup.PATCH("/users/:id/run-background", admin.UpdateRunBackground(s.db))
		adminGroup.PATCH("/users/:id/role", admin.UpdateUserRole(s.db))
		adminGroup.GET("/users/:id/companies", admin.GetUserCompanies(s.db))
		adminGroup.GET("/users/:id/agents", admin.GetUserAgents(s.db))
		adminGroup.GET("/users/:id/landing-pages", admin.GetUserLandingPages(s.db))
		adminGroup.GET("/users/:id/posts", admin.GetUserPosts(s.db))
		adminGroup.GET("/users/:id/waiting-list/count", admin.GetUserWaitingListCount(s.db))
		adminGroup.GET("/companies", admin.ListCompanies(s.db))
		adminGroup.GET("/stats", admin.GetStats(s.db))
		adminGroup.GET("/top-up-requests", admin.ListTopUpRequests(s.db))
		adminGroup.GET("/kampai-waiting-list", waitinglist.ListKampai(s.db))
		adminGroup.GET("/marketplace", admin.ListMarketplaceAgents(s.db, s.agentCfg))
		adminGroup.PATCH("/marketplace/:agentId/:field", admin.ToggleMarketplaceAgent(s.db))
		adminGroup.GET("/configuration", admin.GetConfiguration(s.db))
		adminGroup.PATCH("/configuration", admin.UpdateConfiguration(s.db))
		adminGroup.PATCH("/configuration/referral", admin.UpdateReferralConfig(s.db))
		adminGroup.GET("/analytics", admin.GetAnalytics(s.db))
		adminGroup.GET("/next-features", admin.ListNextFeatures(s.db))
		adminGroup.POST("/test-deploy", admin.TestDeploy(s.appCfg))
		adminGroup.GET("/auth-providers", admin.GetAuthProviders(s.db, s.authCfg))
		adminGroup.PATCH("/auth-providers/:provider", admin.UpdateAuthProvider(s.db, s.authCfg))
		adminGroup.POST("/users/background", admin.UserBackground())
	}
}
