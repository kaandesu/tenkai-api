package landing

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"founders-toolkit-api/internal/a2a"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/models"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func devLog(format string, args ...any) {
	if os.Getenv("APP_ENV") == "development" {
		log.Printf("[DEV] "+format, args...)
	}
}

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

func writeDebugLog(lpID int64, debugInfo string) {
	timestamp := time.Now().Format("20060102_150405")
	debugDir := filepath.Join("debug", timestamp)
	if err := os.MkdirAll(debugDir, 0755); err != nil {
		log.Printf("[landing] id=%d failed to create debug dir: %v", lpID, err)
		return
	}
	logFile := filepath.Join(debugDir, fmt.Sprintf("landing_page_%d.log", lpID))
	if err := os.WriteFile(logFile, []byte(debugInfo), 0644); err != nil {
		log.Printf("[landing] id=%d failed to write debug log: %v", lpID, err)
		return
	}
	log.Printf("[landing] id=%d debug log written to %s", lpID, logFile)
}

func GenerateLandingPage(db *database.Service, agentCfg *config.AgentsConfig) gin.HandlerFunc {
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

			var debugLog strings.Builder
			debugLog.WriteString(fmt.Sprintf("======== LANDING PAGE GENERATION DEBUG LOG ========\n"))
			debugLog.WriteString(fmt.Sprintf("Landing Page ID: %d\n", lpID))
			debugLog.WriteString(fmt.Sprintf("Company ID: %s\n", companyID))
			debugLog.WriteString(fmt.Sprintf("User ID: %d\n", userSnapshot.ID))
			debugLog.WriteString(fmt.Sprintf("Timestamp: %s\n\n", time.Now().Format(time.RFC3339)))

			var brandingDoc, designDoc string
			companyDoc, docErr := db.GetCompanyDoc(companyID, userSnapshot.ID)
			if docErr == nil {
				brandingDoc = companyDoc.BrandingDoc
				designDoc = companyDoc.DesignDoc
				log.Printf("[landing] id=%d company doc loaded (branding=%d chars, design=%d chars)", lpID, len(brandingDoc), len(designDoc))
			} else {
				log.Printf("[landing] id=%d no company doc found, proceeding without branding/design context", lpID)
			}

			// FIXME: i dont use the design doc here
			designDoc = "\n===DESIGN DOC DOESNT EXIST, REFER TO BRANDING IF YOU NEED ===\n"

			debugLog.WriteString("======== IDEA FROM REQUEST ========\n")
			debugLog.WriteString(idea)
			debugLog.WriteString("\n======== END IDEA ========\n\n")

			if brandingDoc != "" {
				debugLog.WriteString("======== BRANDING DOC ========\n")
				debugLog.WriteString(brandingDoc)
				debugLog.WriteString("\n======== END BRANDING DOC ========\n\n")
			}

			var plan string
			cachedPlan, planErr := db.GetAgentPlan(companyID, userSnapshot.ID, "landing_page")
			if planErr == nil {
				log.Printf("[landing] id=%d step 1/3 — using cached plan (%d chars)", lpID, len(cachedPlan.Plan))
				plan = cachedPlan.Plan
				debugLog.WriteString("======== CACHED ORCHESTRATOR PLAN ========\n")
				debugLog.WriteString(plan)
				debugLog.WriteString("\n======== END PLAN ========\n\n")
			} else {
				log.Printf("[landing] id=%d step 1/3 — calling orchestrator to build landing page plan...", lpID)
				var orchErr error
				plan, orchErr = a2a.CallOrchestrator("landing_page", idea, brandingDoc)
				if orchErr != nil {
					fail("orchestrator failed", orchErr)
					return
				}
				log.Printf("[landing] id=%d step 1/3 done — plan ready (%d chars), caching...", lpID, len(plan))
				debugLog.WriteString("======== ORCHESTRATOR PLAN ========\n")
				debugLog.WriteString(plan)
				debugLog.WriteString("\n======== END PLAN ========\n\n")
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

			if designDoc != "" {
				debugLog.WriteString("======== DESIGN DOC ========\n")
				debugLog.WriteString(designDoc)
				debugLog.WriteString("\n======== END DESIGN DOC ========\n\n")
			}

			// Fetch system prompt from database
			systemPrompt, promptErr := db.GetLatestAgentPrompt("landing_page")
			if promptErr != nil {
				log.Printf("[landing] id=%d warning: could not fetch system prompt: %v", lpID, promptErr)
				debugLog.WriteString("======== SYSTEM PROMPT (ERROR) ========\n")
				debugLog.WriteString(fmt.Sprintf("Failed to fetch: %v\n", promptErr))
				debugLog.WriteString("======== END SYSTEM PROMPT ========\n\n")
			} else {
				debugLog.WriteString("======== SYSTEM PROMPT (FROM DATABASE) ========\n")
				debugLog.WriteString(fmt.Sprintf("Prompt ID: %d\n", systemPrompt.ID))
				debugLog.WriteString(fmt.Sprintf("Type: %s\n", systemPrompt.Type))
				debugLog.WriteString(fmt.Sprintf("Version: %d\n", systemPrompt.Version))
				debugLog.WriteString(fmt.Sprintf("Created At: %s\n\n", systemPrompt.CreatedAt.Format(time.RFC3339)))
				debugLog.WriteString(systemPrompt.Prompt)
				debugLog.WriteString("\n======== END SYSTEM PROMPT ========\n\n")
			}

			var existingHTML string
			if latestLP, lpErr := db.GetLatestLandingPageByCompany(companyID, userSnapshot.ID); lpErr == nil {
				existingHTML = latestLP.HTML
				log.Printf("[landing] id=%d existing HTML found (%d bytes), entering update mode", lpID, len(existingHTML))
				debugLog.WriteString(fmt.Sprintf("======== EXISTING HTML (%d bytes) ========\n", len(existingHTML)))
				debugLog.WriteString(existingHTML)
				debugLog.WriteString("\n======== END EXISTING HTML ========\n\n")
			} else {
				log.Printf("[landing] id=%d no existing HTML, creating from scratch", lpID)
				debugLog.WriteString("======== EXISTING HTML ========\nNone (creating from scratch)\n======== END EXISTING HTML ========\n\n")
			}

			planID := uuid.New().String()
			log.Printf("[landing] id=%d step 2/3 — calling frontend agent to generate HTML (plan_id=%s)...", lpID, planID)
			html, agentErr := a2a.CallFrontendAgent(planID, plan, designDoc, existingHTML, companyID)
			if agentErr != nil {
				fail("frontend agent failed", agentErr)
				return
			}
			log.Printf("[landing] id=%d step 2/3 done — HTML received (%d bytes)", lpID, len(html))

			debugLog.WriteString(fmt.Sprintf("======== RAW HTML FROM FRONTEND AGENT (%d bytes) ========\n", len(html)))
			debugLog.WriteString(html)
			debugLog.WriteString("\n======== END RAW HTML ========\n\n")

			html = a2a.SanitizeHTML(html)
			debugLog.WriteString(fmt.Sprintf("======== SANITIZED HTML (%d bytes) ========\n", len(html)))
			debugLog.WriteString(html)
			debugLog.WriteString("\n======== END SANITIZED HTML ========\n\n")

			html = a2a.MinifyHTML(html)
			log.Printf("[landing] id=%d step 3/3 — finalizing (%d bytes after minify)...", lpID, len(html))

			debugLog.WriteString(fmt.Sprintf("======== MINIFIED HTML (%d bytes) ========\n", len(html)))
			debugLog.WriteString(html)
			debugLog.WriteString("\n======== END MINIFIED HTML ========\n\n")

			if dbErr := db.FinalizeLandingPage(lpID, html, "completed"); dbErr != nil {
				fail("failed to finalize landing page", dbErr)
				return
			}
			log.Printf("[landing] id=%d step 3/3 done — landing page completed", lpID)

			// Record agent action for landing page creation
			if mktAgent := agentCfg.FindAgent("Marketing Agent"); mktAgent != nil {
				var companyAgent models.CompanyAgent
				if err := db.DB.Where("company_id = ? AND name = ?", companySnapshot.ID, "Marketing Agent").
					First(&companyAgent).Error; err == nil {
					action := &models.AgentAction{
						AgentID:    companyAgent.ID,
						Operation:  mktAgent.Operation,
						CreditCost: mktAgent.Cost,
					}
					if err := db.CreateAgentAction(action); err != nil {
						log.Printf("[landing] id=%d warning: failed to record agent action: %v", lpID, err)
					}
				} else {
					log.Printf("[landing] id=%d warning: could not find Marketing Agent for company %d: %v", lpID, companySnapshot.ID, err)
				}
			}

			// Write debug log AFTER HTML is created
			debugLog.WriteString("======== GENERATION COMPLETE ========\n")
			writeDebugLog(lpID, debugLog.String())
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
