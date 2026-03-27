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

		lp := &models.LandingPage{
			UserID:    user.ID,
			CompanyID: company.ID,
			HTML:      "",
			Status:    "ongoing",
			Slug:      generateSlug(company.Name),
		}
		if err := db.CreateLandingPage(lp); err != nil {
			log.Printf("[landing] db error creating entry: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create landing page entry"})
			return
		}

		log.Printf("[landing] created entry id=%d for company=%s, starting background generation", lp.ID, companyID)
		c.JSON(http.StatusAccepted, gin.H{"id": lp.ID, "status": "ongoing"})

		go func(lpID int64, userSnapshot models.User, companySnapshot models.Company, idea string) {
			fail := func(msg string, err error) {
				log.Printf("[landing] id=%d error: %s: %v", lpID, msg, err)
				if dbErr := db.FinalizeLandingPage(lpID, "", "failed"); dbErr != nil {
					log.Printf("[landing] id=%d failed to mark as failed: %v", lpID, dbErr)
				}
			}

			var brandingDoc, designDoc string
			companyDoc, docErr := db.GetCompanyDoc(companyID, userSnapshot.ID)
			if docErr == nil {
				brandingDoc = companyDoc.BrandingDoc
				designDoc = companyDoc.DesignDoc
				log.Printf("[landing] id=%d company doc loaded (branding=%d chars, design=%d chars)", lpID, len(brandingDoc), len(designDoc))
			} else {
				log.Printf("[landing] id=%d no company doc found, proceeding without branding/design context", lpID)
			}

			var plan string
			cachedPlan, planErr := db.GetAgentPlan(companyID, userSnapshot.ID, "landing_page")
			if planErr == nil {
				log.Printf("[landing] id=%d step 1/3 — using cached plan (%d chars)", lpID, len(cachedPlan.Plan))
				plan = cachedPlan.Plan
			} else {
				log.Printf("[landing] id=%d step 1/3 — calling orchestrator to build landing page plan...", lpID)
				var orchErr error
				plan, orchErr = a2a.CallOrchestrator("landing_page", idea, brandingDoc)
				if orchErr != nil {
					fail("orchestrator failed", orchErr)
					return
				}
				log.Printf("[landing] id=%d step 1/3 done — plan ready (%d chars), caching...", lpID, len(plan))
				agentPlan := &models.AgentPlan{
					UserID:    userSnapshot.ID,
					CompanyID: companySnapshot.ID,
					Type:      "landing_page",
					Plan:      plan,
				}
				if err := db.CreateAgentPlan(agentPlan); err != nil {
					log.Printf("[landing] id=%d warning: failed to cache plan: %v", lpID, err)
				} else {
					log.Printf("[landing] id=%d plan created and cached (id=%d)", lpID, agentPlan.ID)
				}
			}

			var existingHTML string
			if latestLP, lpErr := db.GetLatestLandingPageByCompany(companyID, userSnapshot.ID); lpErr == nil {
				existingHTML = latestLP.HTML
				log.Printf("[landing] id=%d existing HTML found (%d bytes), entering update mode", lpID, len(existingHTML))
			} else {
				log.Printf("[landing] id=%d no existing HTML, creating from scratch", lpID)
			}

			planID := uuid.New().String()
			log.Printf("[landing] id=%d step 2/3 — calling frontend agent to generate HTML (plan_id=%s)...", lpID, planID)
			html, agentErr := a2a.CallFrontendAgent(planID, plan, designDoc, existingHTML, companyID)
			if agentErr != nil {
				fail("frontend agent failed", agentErr)
				return
			}
			log.Printf("[landing] id=%d step 2/3 done — HTML received (%d bytes)", lpID, len(html))

			html = a2a.SanitizeHTML(html)
			html = a2a.MinifyHTML(html)
			log.Printf("[landing] id=%d step 3/3 — finalizing (%d bytes after minify)...", lpID, len(html))

			if dbErr := db.FinalizeLandingPage(lpID, html, "completed"); dbErr != nil {
				fail("failed to finalize landing page", dbErr)
				return
			}
			log.Printf("[landing] id=%d step 3/3 done — landing page completed", lpID)
		}(lp.ID, user, company, body.Idea)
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
