package projects

import (
	"context"
	"encoding/json"
	"fmt"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/crypto"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/response"
	"founders-toolkit-api/models"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

// marketplaceItem is the public-safe view of a template (no compose internals).
type marketplaceItem struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
	LogoURL     string `json:"logo_url"`
	Category    string `json:"category"`
	DeployCost  int    `json:"deploy_cost"`
}

func marketplaceItems(ts []models.MarketplaceTemplate, appCfg *config.AppConfig) []marketplaceItem {
	out := make([]marketplaceItem, len(ts))
	for i, t := range ts {
		out[i] = marketplaceItem{
			Slug: t.Slug, Name: t.Name, Description: t.Description,
			Icon: t.Icon, LogoURL: t.LogoURL, Category: t.Category,
			DeployCost: TemplateDeployCost(appCfg, t),
		}
	}
	return out
}

// ListTemplates handles GET /projects/templates — the one-click marketplace catalog.
func ListTemplates(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		ts, err := db.ListMarketplaceTemplates()
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to list templates", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Templates", marketplaceItems(ts, appCfg))
	}
}

// PublicMarketplace handles GET /public/marketplace — the same catalog, no auth,
// for the landing page's "open source in one click" section.
func PublicMarketplace(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		ts, err := db.ListMarketplaceTemplates()
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to list templates", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Marketplace", marketplaceItems(ts, appCfg))
	}
}

// TemplateDeployCost returns the credit cost to deploy a template: the
// template's own deploy_cost if set, otherwise the platform default.
func TemplateDeployCost(appCfg *config.AppConfig, tmpl models.MarketplaceTemplate) int {
	if tmpl.DeployCost > 0 {
		return tmpl.DeployCost
	}
	return DeployCost(appCfg)
}

// StartTemplateDeploy creates a project from a marketplace template and kicks
// off deployment asynchronously. Used by both the HTTP handler and the chat tool.
func StartTemplateDeploy(db *database.Service, appCfg *config.AppConfig, userID int64, templateSlug string) (models.Project, error) {
	tmpl, err := db.GetMarketplaceTemplate(templateSlug)
	if err != nil {
		return models.Project{}, fmt.Errorf("template %q not found", templateSlug)
	}

	slug := uniqueSlug(db, tmpl.Name)
	p := models.Project{
		UserID:       userID,
		Slug:         slug,
		Name:         tmpl.Name,
		Source:       "marketplace",
		Status:       "deploying",
		TemplateSlug: tmpl.Slug,
	}
	if err := db.CreateProject(&p); err != nil {
		return p, fmt.Errorf("create project: %w", err)
	}

	// Charge the per-template cost. If the user can't afford it, roll back the
	// project so the chat-tool path (no HTTP credit gate) can't deploy for free.
	if err := db.ChargeCredits(userID, TemplateDeployCost(appCfg, tmpl), "deploy", p.Slug, &p.ID); err != nil {
		_ = db.DeleteProject(p.ID)
		return models.Project{}, err
	}

	// Supabase ships as a vendored official docker-compose stack (not Coolify's
	// native service type). It has its own deploy path: generate secrets, write
	// the full tree + .env to Gitea, deploy via the compose build pack.
	if tmpl.Slug == "supabase" {
		go func(p models.Project) {
			if err := DeploySupabase(db, appCfg, &p); err != nil {
				log.Printf("[projects] DeploySupabase failed for %s: %v", p.Slug, err)
			}
		}(p)
		return p, nil
	}

	if tmpl.Category == "database" {
		go func(p models.Project) {
			if err := ProvisionDatabaseTemplate(db, appCfg, &p); err != nil {
				log.Printf("[projects] ProvisionDatabaseTemplate failed for %s: %v", p.Slug, err)
			}
		}(p)
		return p, nil
	}

	go func(p models.Project, tmpl models.MarketplaceTemplate) {
		ctx := context.Background()
		gc := giteaClient(appCfg)
		repoURL, err := gc.CreateOrgRepo(ctx, p.Slug)
		if err != nil {
			log.Printf("[projects] template repo create failed for %s: %v", p.Slug, err)
			_ = db.UpdateProjectStatus(p.ID, "failed", "could not create repo: "+err.Error())
			return
		}
		if err := gc.WriteFile(ctx, p.Slug, "docker-compose.yml", tmpl.ComposeYAML, "Add template compose"); err != nil {
			log.Printf("[projects] template compose write failed for %s: %v", p.Slug, err)
			_ = db.UpdateProjectStatus(p.ID, "failed", "could not write compose")
			return
		}
		p.GiteaRepoURL = repoURL
		p.DefaultBranch = "main"
		_ = db.UpdateProject(&p)

		if len(tmpl.DefaultEnv) > 0 {
			var defaults map[string]string
			if json.Unmarshal(tmpl.DefaultEnv, &defaults) == nil {
				for k, v := range defaults {
					if enc, e := crypto.Encrypt(v, secretKey()); e == nil {
						_ = db.UpsertProjectEnv(&models.ProjectEnv{
							ProjectID: p.ID, Key: k, Value: enc, IsSecret: true, Source: "agent",
						})
					}
				}
			}
		}

		if err := queueDeploy(db, &p); err != nil {
			log.Printf("[projects] template queueDeploy failed for %s: %v", p.Slug, err)
			_ = db.UpdateProjectStatus(p.ID, "failed", "could not queue deploy")
		}
	}(p, tmpl)

	return p, nil
}

// DeployTemplate handles POST /projects/templates/:templateSlug — one-click deploy.
func DeployTemplate(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)
		p, err := StartTemplateDeploy(db, appCfg, user.ID, c.Param("templateSlug"))
		if err != nil {
			if err.Error() == fmt.Sprintf("template %q not found", c.Param("templateSlug")) {
				response.Respond(c, http.StatusNotFound, "Template not found", nil)
			} else {
				response.Respond(c, http.StatusInternalServerError, err.Error(), nil)
			}
			return
		}
		response.Respond(c, http.StatusAccepted, "Template deployment started", p)
	}
}
