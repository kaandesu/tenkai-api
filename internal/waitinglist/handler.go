package waitinglist

import (
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/models"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

// Submit handles POST /public/waiting-list — no auth required.
// Called directly from the landing page HTML via fetch().
func Submit(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			CompanyID     int64   `json:"company_id"      binding:"required"`
			LandingPageID *int64  `json:"landing_page_id"`
			Email         string  `json:"email"           binding:"required"`
			Name          *string `json:"name"`
			Message       *string `json:"message"`
			SourceURL     *string `json:"source_url"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "fields 'company_id' and 'email' are required"})
			return
		}

		// Resolve the company owner's user_id — avoids exposing it in the request.
		company, err := db.GetCompanyByIDPublic(body.CompanyID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "company not found"})
			return
		}

		entry := &models.WaitingListEntry{
			CompanyID:     body.CompanyID,
			LandingPageID: body.LandingPageID,
			UserID:        company.UserID,
			Email:         body.Email,
			Name:          body.Name,
			Message:       body.Message,
			SourceURL:     body.SourceURL,
		}
		if err := db.CreateWaitingListEntry(entry); err != nil {
			log.Printf("[waiting-list] db error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save entry"})
			return
		}

		log.Printf("[waiting-list] new entry id=%d company=%d email=%s", entry.ID, entry.CompanyID, entry.Email)
		c.JSON(http.StatusCreated, gin.H{"id": entry.ID})
	}
}

// List handles GET /companies/:id/waiting-list — auth required.
func List(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")
		if _, err := db.GetCompanyByID(companyID, user.ID); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "company not found"})
			return
		}

		entries, err := db.GetWaitingListByCompany(companyID, user.ID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch waiting list"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"count": len(entries), "entries": entries})
	}
}
