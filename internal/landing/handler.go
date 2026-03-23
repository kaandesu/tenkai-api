package landing

import (
	"founders-toolkit-api/internal/a2a"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/models"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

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

		plan, err := a2a.CallOrchestrator(body.Idea)
		if err != nil {
			log.Printf("[landing] orchestrator error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "orchestrator failed"})
			return
		}
		log.Printf("[landing] orchestrator returned plan (%d chars)", len(plan))

		planID := uuid.New().String()
		html, err := a2a.CallFrontendAgent(planID, plan)
		if err != nil {
			log.Printf("[landing] frontend agent error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "frontend agent failed"})
			return
		}
		log.Printf("[landing] frontend agent returned html (%d bytes)", len(html))

		html = a2a.SanitizeHTML(html)
		html = a2a.MinifyHTML(html)

		lp := &models.LandingPage{
			UserID:    user.ID,
			CompanyID: company.ID,
			HTML:      html,
		}
		if err := db.CreateLandingPage(lp); err != nil {
			log.Printf("[landing] db error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save landing page"})
			return
		}

		c.JSON(http.StatusCreated, gin.H{"id": lp.ID, "html": lp.HTML})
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
