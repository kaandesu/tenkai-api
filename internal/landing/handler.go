package landing

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"founders-toolkit-api/internal/a2a"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/models"
	"log"
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func generateSlug(companyName string) string {
	re := regexp.MustCompile(`[^a-z0-9]+`)
	base := strings.Trim(re.ReplaceAllString(strings.ToLower(companyName), "-"), "-")
	if base == "" {
		base = "page"
	}
	b := make([]byte, 3)
	rand.Read(b)
	return fmt.Sprintf("%s-%s", base, hex.EncodeToString(b))
}

func GenerateLandingPage(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")
		company, err := db.GetCompanyByID(companyID, user.ID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "company not found"})
			return
		}

		var body struct {
			Idea string `json:"idea" binding:"required"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "field 'idea' is required"})
			return
		}

		log.Printf("[landing] generating for company=%s idea=%q", companyID, body.Idea)

		var brandingDoc, designDoc string
		companyDoc, docErr := db.GetCompanyDoc(companyID, user.ID)
		if docErr == nil {
			brandingDoc = companyDoc.BrandingDoc
			designDoc = companyDoc.DesignDoc
			log.Printf("[landing] company doc loaded (branding=%d chars, design=%d chars)", len(brandingDoc), len(designDoc))
		} else {
			log.Printf("[landing] no company doc found, proceeding without branding/design context")
		}

		var plan string
		cachedPlan, planErr := db.GetAgentPlan(companyID, user.ID, "landing_page")
		if planErr == nil {
			log.Printf("[landing] step 1/3 — using cached plan (%d chars)", len(cachedPlan.Plan))
			plan = cachedPlan.Plan
		} else {
			log.Printf("[landing] step 1/3 — calling orchestrator to build landing page plan...")
			plan, err = a2a.CallOrchestrator(body.Idea, brandingDoc)
			if err != nil {
				log.Printf("[landing] orchestrator error: %v", err)
				c.JSON(http.StatusInternalServerError, gin.H{"error": "orchestrator failed"})
				return
			}
			log.Printf("[landing] step 1/3 done — plan ready (%d chars), caching...", len(plan))
			agentPlan := &models.AgentPlan{
				UserID:    user.ID,
				CompanyID: company.ID,
				Type:      "landing_page",
				Plan:      plan,
			}
			if err := db.CreateAgentPlan(agentPlan); err != nil {
				log.Printf("[landing] warning: failed to cache plan: %v", err)
			} else {
				log.Printf("[landing] plan created and cached (id=%d)", agentPlan.ID)
			}
		}

		var existingHTML string
		if latestLP, lpErr := db.GetLatestLandingPageByCompany(companyID, user.ID); lpErr == nil {
			existingHTML = latestLP.HTML
			log.Printf("[landing] existing HTML found (%d bytes), entering update mode", len(existingHTML))
		} else {
			log.Printf("[landing] no existing HTML, creating from scratch")
		}

		planID := uuid.New().String()
		log.Printf("[landing] step 2/3 — calling frontend agent to generate HTML (plan_id=%s)...", planID)
		html, err := a2a.CallFrontendAgent(planID, plan, designDoc, existingHTML, companyID)
		if err != nil {
			log.Printf("[landing] frontend agent error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "frontend agent failed"})
			return
		}
		log.Printf("[landing] step 2/3 done — HTML received (%d bytes)", len(html))

		html = a2a.SanitizeHTML(html)
		html = a2a.MinifyHTML(html)
		log.Printf("[landing] step 3/3 — saving to database (%d bytes after minify)...", len(html))

		lp := &models.LandingPage{
			UserID:    user.ID,
			CompanyID: company.ID,
			HTML:      html,
			Slug:      generateSlug(company.Name),
		}
		if err := db.CreateLandingPage(lp); err != nil {
			log.Printf("[landing] db error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save landing page"})
			return
		}
		log.Printf("[landing] step 3/3 done — landing page saved (id=%d)", lp.ID)

		c.JSON(http.StatusCreated, gin.H{"id": lp.ID, "html": lp.HTML})
	}
}

func ListLandingPages(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")
		if _, err := db.GetCompanyByID(companyID, user.ID); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "company not found"})
			return
		}

		entries, err := db.GetLandingPagesByCompany(companyID, user.ID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch landing pages"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"count": len(entries), "landing_pages": entries})
	}
}

func GetLandingPage(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")
		pageID := c.Param("pageId")

		lp, err := db.GetLandingPageByID(pageID, companyID, user.ID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "landing page not found"})
			return
		}

		c.JSON(http.StatusOK, lp)
	}
}

func GetLatestLandingPage(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")
		if _, err := db.GetCompanyByID(companyID, user.ID); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "company not found"})
			return
		}

		lp, err := db.GetLatestLandingPageByCompany(companyID, user.ID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "no landing page found"})
			return
		}

		c.JSON(http.StatusOK, lp)
	}
}

func SetPublished(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")
		pageID := c.Param("pageId")

		var body struct {
			Published bool `json:"published"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "field 'published' (bool) is required"})
			return
		}

		if err := db.SetLandingPagePublished(pageID, companyID, user.ID, body.Published); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				c.JSON(http.StatusNotFound, gin.H{"error": "landing page not found"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update"})
			return
		}

		action := "unpublished"
		if body.Published {
			action = "published"
		}
		log.Printf("[landing] page %s %s by user %d", pageID, action, user.ID)
		c.JSON(http.StatusOK, gin.H{"published": body.Published})
	}
}

func ServePage(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		slug := c.Param("slug")
		lp, err := db.GetLandingPageBySlug(slug)
		if err != nil || !lp.Published {
			c.Status(http.StatusNotFound)
			return
		}
		c.Header("Content-Type", "text/html; charset=utf-8")
		c.String(http.StatusOK, lp.HTML)
	}
}
