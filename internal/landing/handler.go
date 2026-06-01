package landing

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"founders-toolkit-api/internal/a2a"
	"founders-toolkit-api/internal/actions"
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

// RunLandingPageGeneration runs the full landing page generation pipeline.
// It creates the LandingPage record, calls orchestrator + frontend agent, and finalizes.
// This function is blocking — callers should invoke it in a goroutine.
func RunLandingPageGeneration(db *database.Service, agentCfg *config.AgentsConfig, userID int64, companyID int64, idea string) {
	companyIDStr := fmt.Sprintf("%d", companyID)

	company, err := db.GetCompanyByIDPublic(companyID)
	if err != nil {
		log.Printf("[landing] company %d not found: %v", companyID, err)
		return
	}

	lp := &models.LandingPage{
		UserID:    userID,
		CompanyID: companyID,
		HTML:      "",
		Status:    "ongoing",
		Slug:      generateSlug(company.Name),
	}
	if err := db.CreateLandingPage(lp); err != nil {
		log.Printf("[landing] db error creating entry: %v", err)
		return
	}
	lpID := lp.ID
	log.Printf("[landing] created entry id=%d for company=%d, starting generation", lpID, companyID)

	fail := func(msg string, err error) {
		log.Printf("[landing] id=%d error: %s: %v", lpID, msg, err)
		if dbErr := db.FinalizeLandingPage(lpID, "", "failed"); dbErr != nil {
			log.Printf("[landing] id=%d failed to mark as failed: %v", lpID, dbErr)
		}
	}

	var debugLog strings.Builder
	debugLog.WriteString(fmt.Sprintf("======== LANDING PAGE GENERATION DEBUG LOG ========\n"))
	debugLog.WriteString(fmt.Sprintf("Landing Page ID: %d\n", lpID))
	debugLog.WriteString(fmt.Sprintf("Company ID: %d\n", companyID))
	debugLog.WriteString(fmt.Sprintf("User ID: %d\n", userID))
	debugLog.WriteString(fmt.Sprintf("Timestamp: %s\n\n", time.Now().Format(time.RFC3339)))

	var brandingDoc, designDoc string
	companyDoc, docErr := db.GetCompanyDoc(companyIDStr, userID)
	if docErr == nil {
		brandingDoc = companyDoc.BrandingDoc
		designDoc = companyDoc.DesignDoc
		log.Printf("[landing] id=%d company doc loaded (branding=%d chars, design=%d chars)", lpID, len(brandingDoc), len(designDoc))
	} else {
		log.Printf("[landing] id=%d no company doc found, proceeding without branding/design context", lpID)
	}

	// FIXME: i dont use the design doc here
	designDoc = "\n===DESIGN DOC DOESNT EXIST, REFER TO BRANDING IF YOU NEED ===\n"

	// Build a rich context for the orchestrator: stored onboarding idea + founder
	// preferences + the specific request from this generation call.
	var contextParts []string
	contextParts = append(contextParts, "## Company Name\n"+company.Name)
	if docErr == nil {
		if companyDoc.CompanyIdea != "" {
			contextParts = append(contextParts, "## Company Background\n"+companyDoc.CompanyIdea)
		}
		if companyDoc.PreferenceDoc != "" {
			contextParts = append(contextParts, "## Founder Preferences\n"+companyDoc.PreferenceDoc)
		}
	}
	if idea != "" {
		contextParts = append(contextParts, "## Landing Page Request\n"+idea)
	}
	contextForOrchestrator := idea
	if len(contextParts) > 0 {
		contextForOrchestrator = strings.Join(contextParts, "\n\n")
	}

	debugLog.WriteString("======== IDEA FROM REQUEST ========\n")
	debugLog.WriteString(idea)
	debugLog.WriteString("\n======== END IDEA ========\n\n")
	debugLog.WriteString("======== FULL ORCHESTRATOR CONTEXT ========\n")
	debugLog.WriteString(contextForOrchestrator)
	debugLog.WriteString("\n======== END ORCHESTRATOR CONTEXT ========\n\n")

	if brandingDoc != "" {
		debugLog.WriteString("======== BRANDING DOC ========\n")
		debugLog.WriteString(brandingDoc)
		debugLog.WriteString("\n======== END BRANDING DOC ========\n\n")
	}

	// Hash branding + full context to detect when the plan needs regenerating.
	hashBytes := sha256.Sum256([]byte(brandingDoc + contextForOrchestrator))
	cacheHash := fmt.Sprintf("%x", hashBytes)

	var plan string
	cachedPlan, planErr := db.GetAgentPlan(companyIDStr, userID, "landing_page")
	if planErr == nil && cachedPlan.ContextHash == cacheHash {
		log.Printf("[landing] id=%d step 1/3 — context unchanged, reusing cached plan (%d chars)", lpID, len(cachedPlan.Plan))
		plan = cachedPlan.Plan
		debugLog.WriteString("======== CACHED ORCHESTRATOR PLAN (hash match) ========\n")
		debugLog.WriteString(plan)
		debugLog.WriteString("\n======== END PLAN ========\n\n")
	} else {
		if planErr == nil {
			log.Printf("[landing] id=%d step 1/3 — context changed, regenerating plan...", lpID)
		} else {
			log.Printf("[landing] id=%d step 1/3 — no cached plan, calling orchestrator...", lpID)
		}
		var orchErr error
		plan, orchErr = a2a.CallOrchestrator("landing_page", contextForOrchestrator, brandingDoc)
		if orchErr != nil {
			fail("orchestrator failed", orchErr)
			return
		}
		log.Printf("[landing] id=%d step 1/3 done — plan ready (%d chars), caching...", lpID, len(plan))
		debugLog.WriteString("======== ORCHESTRATOR PLAN ========\n")
		debugLog.WriteString(plan)
		debugLog.WriteString("\n======== END PLAN ========\n\n")
		if err := db.UpsertAgentPlan(companyIDStr, userID, "landing_page", plan, cacheHash); err != nil {
			log.Printf("[landing] id=%d warning: failed to cache plan: %v", lpID, err)
		} else {
			log.Printf("[landing] id=%d plan cached with hash %s", lpID, cacheHash[:8])
		}
	}

	if designDoc != "" {
		debugLog.WriteString("======== DESIGN DOC ========\n")
		debugLog.WriteString(designDoc)
		debugLog.WriteString("\n======== END DESIGN DOC ========\n\n")
	}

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
	if latestLP, lpErr := db.GetLatestLandingPageByCompany(companyIDStr, userID); lpErr == nil {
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
	html, agentErr := a2a.CallFrontendAgent(planID, plan, designDoc, existingHTML, companyIDStr)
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

	actions.RecordAgentAction(db, agentCfg, companyID, "Developer Agent")

	debugLog.WriteString("======== GENERATION COMPLETE ========\n")
	writeDebugLog(lpID, debugLog.String())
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

		c.JSON(http.StatusAccepted, gin.H{"status": "ongoing"})

		go RunLandingPageGeneration(db, agentCfg, user.ID, company.ID, body.Idea)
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

// ServePageFromSubdomain is a middleware that checks if the request is coming
// from a subdomain and serves the matching published landing page inline,
// keeping the subdomain URL intact. Skips non-subdomain hosts and passes
// through to normal routing otherwise.
func ServePageFromSubdomain(db *database.Service) gin.HandlerFunc {
	baseDomain := os.Getenv("BASE_DOMAIN") // e.g. "yourdomain.com"

	return func(c *gin.Context) {
		if baseDomain == "" {
			c.Next()
			return
		}

		host := c.Request.Host
		// Strip port if present (e.g. localhost:8080)
		if idx := strings.LastIndex(host, ":"); idx != -1 {
			host = host[:idx]
		}

		// Must end with .baseDomain and have something before it
		suffix := "." + baseDomain
		if !strings.HasSuffix(host, suffix) {
			c.Next()
			return
		}

		subdomain := strings.TrimSuffix(host, suffix)
		// Ignore empty, www, or api subdomains
		if subdomain == "" || subdomain == "www" || subdomain == "api" {
			c.Next()
			return
		}

		lp, err := db.GetLandingPageBySlug(subdomain)
		if err != nil || !lp.Published {
			c.Status(http.StatusNotFound)
			c.Abort()
			return
		}

		c.Header("Content-Type", "text/html; charset=utf-8")
		c.String(http.StatusOK, lp.HTML)
		c.Abort()
	}
}
