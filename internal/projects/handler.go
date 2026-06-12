package projects

import (
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/crypto"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/deployer"
	"founders-toolkit-api/internal/posthog"
	"founders-toolkit-api/internal/response"
	"founders-toolkit-api/models"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// RequireCredits pre-checks the user can afford a deploy (no deduction here — the
// actual charge + ledger row happens in the service once the action is set up).
func RequireCredits(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)
		cost := DeployCost(appCfg)
		if user.Credits < int64(cost) {
			c.AbortWithStatusJSON(http.StatusPaymentRequired, gin.H{
				"error": "insufficient credits", "required": cost, "available": user.Credits,
			})
			return
		}
		c.Next()
	}
}

// RequireTemplateCredits pre-checks the user can afford a marketplace template
// deploy, using the template's own per-deploy cost (falls back to the default).
func RequireTemplateCredits(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)
		cost := DeployCost(appCfg)
		if tmpl, err := db.GetMarketplaceTemplate(c.Param("templateSlug")); err == nil {
			cost = TemplateDeployCost(appCfg, tmpl)
		}
		if user.Credits < int64(cost) {
			c.AbortWithStatusJSON(http.StatusPaymentRequired, gin.H{
				"error": "insufficient credits", "required": cost, "available": user.Credits,
			})
			return
		}
		c.Next()
	}
}

// ownedProject loads a project by slug and verifies the caller owns it.
func ownedProject(c *gin.Context, db *database.Service) (models.Project, models.User, bool) {
	user := c.MustGet("user").(models.User)
	p, err := db.GetProjectBySlugForUser(c.Param("slug"), user.ID)
	if err != nil {
		response.Respond(c, http.StatusNotFound, "Project not found", nil)
		return p, user, false
	}
	return p, user, true
}

// ImportProject handles POST /projects — import a public GitHub repo.
func ImportProject(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)

		var body struct {
			OriginURL      string `json:"origin_url"`
			Name           string `json:"name"`
			InstallationID int64  `json:"installation_id"` // private path (GitHub App)
			RepoFullName   string `json:"repo_full_name"`  // 'owner/repo'
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		// Private path: a GitHub App installation + repo were chosen. We create a
		// draft (connected, not deployed) — the deploy is kicked off from the
		// project's chat. Idempotent on the repo so re-picking opens the same draft.
		if body.InstallationID != 0 && strings.TrimSpace(body.RepoFullName) != "" {
			ref, err := resolvePrivateRepo(c.Request.Context(), db, user.ID, body.InstallationID, body.RepoFullName)
			if err != nil {
				response.Respond(c, http.StatusBadRequest, err.Error(), nil)
				return
			}
			if existing, err := db.GetProjectByGithubRepoID(user.ID, ref.RepoID); err == nil {
				response.Respond(c, http.StatusOK, "Project already connected", existing)
				return
			}
			p, err := CreateDraftProject(db, user.ID, ref)
			if err != nil {
				response.Respond(c, http.StatusInternalServerError, "Failed to create project", nil)
				return
			}
			response.Respond(c, http.StatusAccepted, "Repo connected", p)
			return
		}

		// Public path (unchanged): import by URL — deploys immediately, so charge.
		origin := strings.TrimSpace(body.OriginURL)
		if !strings.HasPrefix(origin, "http://") && !strings.HasPrefix(origin, "https://") {
			response.Respond(c, http.StatusBadRequest, "origin_url must be a public http(s) git URL", nil)
			return
		}
		if cost := DeployCost(appCfg); user.Credits < int64(cost) {
			c.AbortWithStatusJSON(http.StatusPaymentRequired, gin.H{
				"error": "insufficient credits", "required": cost, "available": user.Credits,
			})
			return
		}

		p, err := StartImport(db, appCfg, user.ID, origin, body.Name)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to create project", nil)
			return
		}
		response.Respond(c, http.StatusAccepted, "Project import started", p)
	}
}

// UploadProject handles POST /projects/upload — create a project from files the
// user dragged onto the General chat. Multipart: a "name" field (the title) plus
// repeated "files" parts whose filename carries the repo-relative path. Bytes are
// junk-filtered + size-capped, then pushed to a fresh private Gitea repo and the
// analyze→deploy pipeline is kicked off (matches the public-import deploy charge).
func UploadProject(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)

		if cost := DeployCost(appCfg); user.Credits < int64(cost) {
			c.AbortWithStatusJSON(http.StatusPaymentRequired, gin.H{
				"error": "insufficient credits", "required": cost, "available": user.Credits,
			})
			return
		}

		// Hard cap the request body so a huge drop can't exhaust memory/disk even
		// if the client bypasses its own check. Headroom over MaxUploadBytes covers
		// multipart boundaries + the post-filter junk we accept and then drop.
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, MaxUploadBytes*2)
		form, err := c.MultipartForm()
		if err != nil {
			response.Respond(c, http.StatusBadRequest, "Invalid upload: "+err.Error(), nil)
			return
		}

		name := c.PostForm("name")
		parts := form.File["files"]
		if len(parts) == 0 {
			response.Respond(c, http.StatusBadRequest, "No files in upload", nil)
			return
		}

		files := make([]UploadFile, 0, len(parts))
		for _, fh := range parts {
			f, err := fh.Open()
			if err != nil {
				response.Respond(c, http.StatusBadRequest, "Could not read uploaded file", nil)
				return
			}
			content, err := io.ReadAll(f)
			f.Close()
			if err != nil {
				response.Respond(c, http.StatusBadRequest, "Could not read uploaded file", nil)
				return
			}
			// The client sends the repo-relative path as the part filename.
			files = append(files, UploadFile{Path: fh.Filename, Content: content})
		}

		// A single .zip is unpacked server-side into its contents.
		if len(files) == 1 && strings.HasSuffix(strings.ToLower(files[0].Path), ".zip") {
			expanded, err := ExpandZip(files[0].Content)
			if err != nil {
				response.Respond(c, http.StatusBadRequest, "Could not read zip: "+err.Error(), nil)
				return
			}
			files = expanded
		}

		filtered, err := FilterUploadFiles(files)
		if err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		p, err := StartUpload(db, appCfg, user.ID, name, filtered)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to create project", nil)
			return
		}
		response.Respond(c, http.StatusAccepted, "Upload started", p)
	}
}

// ListProjects handles GET /projects.
func ListProjects(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)
		ps, err := db.ListProjectsByUser(user.ID)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to list projects", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Projects", ps)
	}
}

// GetProject handles GET /projects/:slug — project + latest build/deploy status + add-ons.
func GetProject(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, _, ok := ownedProject(c, db)
		if !ok {
			return
		}
		buildTask, _ := db.GetLatestBuildTaskForProject(p.ID, p.Slug)
		deployTask, _ := db.GetLatestDeployTaskForProject(p.ID, p.Slug)
		addons, _ := db.GetProjectAddons(p.ID)

		response.Respond(c, http.StatusOK, "Project", gin.H{
			"project":     p,
			"build_task":  buildTask,
			"deploy_task": deployTask,
			"addons":      addons,
		})
	}
}

// RedeployProject handles POST /projects/:slug/redeploy.
func RedeployProject(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, user, ok := ownedProject(c, db)
		if !ok {
			return
		}
		if err := Redeploy(db, appCfg, user.ID, &p); err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to queue deploy", nil)
			return
		}
		response.Respond(c, http.StatusAccepted, "Redeploy queued", nil)
	}
}

// ResyncProject handles POST /projects/:slug/resync — pull latest code from the
// origin repo and rebuild. The supervisor's project playbook fetches origin and
// merges, preserving our scaffolding commits, then redeploys.
func ResyncProject(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, user, ok := ownedProject(c, db)
		if !ok {
			return
		}
		if err := Resync(db, appCfg, user.ID, &p); err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to queue resync", nil)
			return
		}
		response.Respond(c, http.StatusAccepted, "Resync queued", nil)
	}
}

// SetAutoSync handles PUT /projects/:slug/auto-sync — toggle push-triggered
// auto-redeploy. Free, no credit gate. Body: {"enabled": bool}.
func SetAutoSync(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, _, ok := ownedProject(c, db)
		if !ok {
			return
		}
		var body struct {
			Enabled bool `json:"enabled"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, "enabled (bool) is required", nil)
			return
		}
		p.AutoSyncEnabled = body.Enabled
		if err := db.UpdateProject(&p); err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to update auto-sync", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Auto-sync updated", gin.H{"auto_sync_enabled": p.AutoSyncEnabled})
	}
}

// GetProjectStats handles GET /projects/:slug/stats — analytics for the project panel.
func GetProjectStats(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, _, ok := ownedProject(c, db)
		if !ok {
			return
		}
		stats, err := db.GetProjectStatsForProject(p.ID, p.Slug)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to load stats", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Stats", stats)
	}
}

// GetProjectLogs handles GET /projects/:slug/logs?lines=N — real Coolify container logs.
func GetProjectLogs(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, _, ok := ownedProject(c, db)
		if !ok {
			return
		}
		if p.CoolifyAppUUID == "" {
			response.Respond(c, http.StatusNotFound, "No Coolify app yet", nil)
			return
		}
		lines, _ := strconv.Atoi(c.DefaultQuery("lines", "200"))
		if lines <= 0 || lines > 1000 {
			lines = 200
		}
		cc := deployer.NewCoolifyClient(
			appCfg.Deployer.CoolifyURL, os.Getenv("COOLIFY_TOKEN"),
			appCfg.Deployer.CoolifyProjectUUID, appCfg.Deployer.CoolifyEnvironmentUUID,
			appCfg.Deployer.CoolifyServerUUID, appCfg.Deployer.CoolifyPrivateKeyUUID,
		)
		logs, err := cc.GetContainerLogs(p.CoolifyAppUUID, lines)
		if err != nil {
			response.Respond(c, http.StatusBadGateway, "Could not fetch logs: "+err.Error(), nil)
			return
		}
		response.Respond(c, http.StatusOK, "Logs", gin.H{"logs": logs})
	}
}

// GetDeployHistory handles GET /projects/:slug/deploys?limit=30 — for the history chart.
func GetDeployHistory(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, _, ok := ownedProject(c, db)
		if !ok {
			return
		}
		limit, _ := strconv.Atoi(c.DefaultQuery("limit", "30"))
		if limit <= 0 || limit > 100 {
			limit = 30
		}
		tasks, err := db.GetDeployHistoryForProject(p.ID, p.Slug, limit)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to load history", nil)
			return
		}
		type row struct {
			ID        string  `json:"id"`
			Status    string  `json:"status"`
			CreatedAt string  `json:"created_at"`
			Duration  *string `json:"duration_s,omitempty"`
		}
		out := make([]row, len(tasks))
		for i, t := range tasks {
			r := row{ID: t.ID, Status: t.Status, CreatedAt: t.CreatedAt.Format("2006-01-02")}
			if t.CompletedAt != nil {
				d := int(t.CompletedAt.Sub(t.CreatedAt).Seconds())
				ds := strconv.Itoa(d)
				r.Duration = &ds
			}
			out[i] = r
		}
		response.Respond(c, http.StatusOK, "Deploy history", out)
	}
}

// LifecycleAction handles POST /projects/:slug/start|stop|restart via Coolify API.
func LifecycleAction(db *database.Service, appCfg *config.AppConfig, action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, _, ok := ownedProject(c, db)
		if !ok {
			return
		}
		if p.CoolifyAppUUID == "" {
			response.Respond(c, http.StatusNotFound, "No Coolify app associated with this project", nil)
			return
		}
		cc := deployer.NewCoolifyClient(
			appCfg.Deployer.CoolifyURL, os.Getenv("COOLIFY_TOKEN"),
			appCfg.Deployer.CoolifyProjectUUID, appCfg.Deployer.CoolifyEnvironmentUUID,
			appCfg.Deployer.CoolifyServerUUID, appCfg.Deployer.CoolifyPrivateKeyUUID,
		)
		var err error
		switch action {
		case "start":
			err = cc.StartApplication(p.CoolifyAppUUID)
		case "stop":
			err = cc.StopApplication(p.CoolifyAppUUID)
		case "restart":
			err = cc.RestartApplication(p.CoolifyAppUUID)
		default:
			response.Respond(c, http.StatusBadRequest, "Unknown action", nil)
			return
		}
		if err != nil {
			response.Respond(c, http.StatusBadGateway, "Action failed: "+err.Error(), nil)
			return
		}
		response.Respond(c, http.StatusOK, action+" queued", nil)
	}
}

// ApplyEnv handles POST /projects/:slug/apply-env — redeploys with current env (charges credits).
func ApplyEnv(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, user, ok := ownedProject(c, db)
		if !ok {
			return
		}
		if err := Redeploy(db, appCfg, user.ID, &p); err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to queue redeploy", nil)
			return
		}
		response.Respond(c, http.StatusAccepted, "Redeploy queued", nil)
	}
}

// RequireAnalyticsCost pre-checks the user can afford enabling analytics.
func RequireAnalyticsCost(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)
		cost := AnalyticsCost(appCfg)
		if user.Credits < int64(cost) {
			c.AbortWithStatusJSON(http.StatusPaymentRequired, gin.H{
				"error": "insufficient credits", "required": cost, "available": user.Credits,
			})
			return
		}
		c.Next()
	}
}

// EnableAnalyticsHandler handles POST /projects/:slug/analytics/enable.
func EnableAnalyticsHandler(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, user, ok := ownedProject(c, db)
		if !ok {
			return
		}
		if err := EnableAnalytics(db, appCfg, user.ID, &p); err != nil {
			status := http.StatusInternalServerError
			if err.Error() == "analytics already enabled for this project" {
				status = http.StatusConflict
			}
			response.Respond(c, status, err.Error(), nil)
			return
		}
		response.Respond(c, http.StatusAccepted, "Analytics enabled — agent is injecting PostHog into your code", p)
	}
}

// GetAnalyticsHandler handles GET /projects/:slug/analytics — proxies PostHog HogQL queries.
func GetAnalyticsHandler(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, _, ok := ownedProject(c, db)
		if !ok {
			return
		}
		if !p.AnalyticsEnabled || p.PosthogGroupKey == "" {
			response.Respond(c, http.StatusNotFound, "Analytics not enabled for this project", nil)
			return
		}
		ph := posthog.New(appCfg.PostHog.Host, appCfg.PostHog.PersonalAPIKey)
		if !ph.Configured() {
			response.Respond(c, http.StatusBadGateway, "Could not fetch analytics: PostHog personal API key is not configured", nil)
			return
		}
		data, err := ph.QueryAnalytics(sharedPostHogProjectID(appCfg), p.PosthogGroupKey)
		if err != nil {
			response.Respond(c, http.StatusBadGateway, "Could not fetch analytics: "+err.Error(), nil)
			return
		}
		response.Respond(c, http.StatusOK, "Analytics", data)
	}
}

// GetConnectionInfo handles GET /projects/:slug/connection — returns decrypted connection
// details for database-template projects so users can copy their credentials.
func GetConnectionInfo(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, _, ok := ownedProject(c, db)
		if !ok {
			return
		}
		if p.TemplateSlug == "" {
			response.Respond(c, http.StatusNotFound, "No connection details for this project", nil)
			return
		}
		envs, err := db.GetProjectEnvs(p.ID)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to load credentials", nil)
			return
		}
		envMap := make(map[string]models.ProjectEnv, len(envs))
		for _, e := range envs {
			envMap[e.Key] = e
		}
		get := func(k string) string {
			if e, ok := envMap[k]; ok && e.Value != "" {
				if plain, decErr := crypto.Decrypt(e.Value, secretKey()); decErr == nil {
					return plain
				}
			}
			return ""
		}
		switch p.TemplateSlug {
		case "supabase":
			base := strings.TrimRight(get("SUPABASE_URL"), "/")
			response.Respond(c, http.StatusOK, "Connection info", gin.H{
				"type":               "supabase",
				"url":                base,
				"anon_key":           get("SUPABASE_ANON_KEY"),
				"service_role_key":   get("SUPABASE_SERVICE_ROLE_KEY"),
				"dashboard_url":      base,
				"dashboard_user":     get("DASHBOARD_USER"),
				"dashboard_password": get("DASHBOARD_PASSWORD"),
				"postgres_password":  get("POSTGRES_PASSWORD"),
				"rest_url":           base + "/rest/v1",
				"auth_url":           base + "/auth/v1",
				"storage_url":        base + "/storage/v1",
			})
		default:
			response.Respond(c, http.StatusOK, "Connection info", gin.H{
				"type":           p.TemplateSlug,
				"host":           get("POSTGRES_HOST"),
				"port":           get("POSTGRES_PORT"),
				"user":           get("POSTGRES_USER"),
				"password":       get("POSTGRES_PASSWORD"),
				"db_name":        get("POSTGRES_DB"),
				"connection_url": get("DATABASE_EXTERNAL_URL"),
			})
		}
	}
}

// DeleteProject handles DELETE /projects/:slug — destroy the Coolify app and remove the project.
func DeleteProject(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, _, ok := ownedProject(c, db)
		if !ok {
			return
		}
		if err := Destroy(db, appCfg, &p); err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to delete project", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Project deleted", nil)
	}
}
