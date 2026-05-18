package companies

import (
	"context"
	"errors"
	"fmt"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/gitea"
	"founders-toolkit-api/internal/response"
	"founders-toolkit-api/models"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
)

var nonAlphanumRe = regexp.MustCompile(`[^a-z0-9]+`)

func GenerateSlug(name string) string {
	s := strings.ToLower(name)
	s = nonAlphanumRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		s = "company"
	}
	return s
}

func CreateCompany(db *database.Service, agentCfg *config.AgentsConfig, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		var body struct {
			Name           string `json:"name" binding:"required"`
			Description    string `json:"description"`
			LandingPageURL string `json:"landing_page_url"`
			Type           string `json:"type"`
			LogoURL        string `json:"logo_url"`
		}

		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		baseSlug := GenerateSlug(body.Name)
		company := models.Company{
			UserID:         user.ID,
			Name:           body.Name,
			Description:    body.Description,
			LandingPageURL: body.LandingPageURL,
			Type:           body.Type,
			LogoURL:        body.LogoURL,
		}

		var createErr error
		for i := 0; i <= 10; i++ {
			if i == 0 {
				company.Slug = baseSlug
			} else {
				company.Slug = fmt.Sprintf("%s-%d", baseSlug, i+1)
			}
			createErr = db.CreateCompany(&company)
			if createErr == nil {
				break
			}
			var pgErr *pgconn.PgError
			if errors.As(createErr, &pgErr) && pgErr.Code == "23505" {
				continue
			}
			response.Respond(c, http.StatusInternalServerError, "Failed to create company", nil)
			return
		}
		if createErr != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to create company", nil)
			return
		}

		if err := db.SeedCompanyAgents(company.ID, user.ID, agentCfg); err != nil {
			log.Printf("failed to seed agents for company %d: %v", company.ID, err)
		}

		// Background: create Gitea repo from template and write IDEA.md
		go func(c models.Company) {
			gc := gitea.NewClient(appCfg.Gitea.URL, os.Getenv("GITEA_TOKEN"), appCfg.Gitea.Org)
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			if _, _, err := gc.ForkTemplate(ctx, c.Slug, appCfg.Gitea.TemplateOwner, appCfg.Gitea.TemplateRepo); err != nil {
				log.Printf("[company] failed to create Gitea repo for %s: %v", c.Slug, err)
				return
			}
			_ = gc.EnsureLabels(ctx, c.Slug)
			_ = gc.WriteFile(ctx, c.Slug, "IDEA.md", fmt.Sprintf("# %s\n\nAdd your product idea to generate a full IDEA.md.\n", c.Name), "Initial IDEA.md")
		}(company)

		response.Respond(c, http.StatusCreated, "Company created successfully", company)
	}
}

func GetCompanies(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companies, err := db.GetCompaniesByUserID(user.ID)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to fetch companies", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Companies fetched successfully", companies)
	}
}

func GetMyCompany(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companies, err := db.GetCompaniesByUserID(user.ID)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to fetch company", nil)
			return
		}

		if len(companies) == 0 {
			response.Respond(c, http.StatusNotFound, "No company found", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Company fetched successfully", companies[0])
	}
}

func GetCompany(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		id := c.Param("id")

		company, err := db.GetCompanyByID(id, user.ID)
		if err != nil {
			response.Respond(c, http.StatusNotFound, "Company not found", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Company fetched successfully", company)
	}
}

func EditCompany(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		id := c.Param("id")

		var body struct {
			Name           *string `json:"name"`
			Description    *string `json:"description"`
			LandingPageURL *string `json:"landing_page_url"`
			Type           *string `json:"type"`
			LogoURL        *string `json:"logo_url"`
		}

		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		updates := map[string]any{}
		if body.Name != nil {
			updates["name"] = *body.Name
		}
		if body.Description != nil {
			updates["description"] = *body.Description
		}
		if body.LandingPageURL != nil {
			updates["landing_page_url"] = *body.LandingPageURL
		}
		if body.Type != nil {
			updates["type"] = *body.Type
		}
		if body.LogoURL != nil {
			updates["logo_url"] = *body.LogoURL
		}

		company, err := db.UpdateCompany(id, user.ID, updates)
		if err != nil {
			response.Respond(c, http.StatusNotFound, "Company not found", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Company updated successfully", company)
	}
}

func DeleteCompany(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		id := c.Param("id")

		if err := db.DeleteCompany(id, user.ID); err != nil {
			response.Respond(c, http.StatusNotFound, "Company not found", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Company deleted successfully", nil)
	}
}

