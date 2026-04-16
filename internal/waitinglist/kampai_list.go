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
func KampaiListSubmit(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Email  string `json:"email"           binding:"required"`
			Idea   string `json:"idea"`
			Budget int64  `json:"budget"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "fields 'company_id' and 'email' are required"})
			return
		}

		entry := &models.KampaiWaitingListEntry{
			Email:  body.Email,
			Idea:   body.Idea,
			Budget: body.Budget,
		}
		if err := db.CreateKampaiWaitingListEntry(entry); err != nil {
			log.Printf("[waiting-list] db error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save entry"})
			return
		}

		log.Printf("[waiting-list] new entry id=%d email=%s", entry.ID, entry.Email)
		c.JSON(http.StatusCreated, gin.H{"id": entry.ID})
	}
}

// List handles GET /admin/kampai-waiting-list
func ListKampai(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		entries, err := db.GetKampaiWaitingList()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch kampai waiting list"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"count": len(entries), "entries": entries})
	}
}
