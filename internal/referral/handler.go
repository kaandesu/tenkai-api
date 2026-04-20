package referral

import (
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/response"
	"founders-toolkit-api/models"
	"net/http"

	"github.com/gin-gonic/gin"
)

// GetOrCreate creates a referral link for the user if one doesn't exist yet, or returns the existing one.
// POST /referral
func GetOrCreate(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)
		referral, err := db.GetOrCreateReferral(user.ID)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to get referral link", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Referral link ready", gin.H{"id": referral.ID})
	}
}

// GetMe returns the user's referral link and usage stats.
// GET /referral/me
func GetMe(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)
		referral, err := db.GetOrCreateReferral(user.ID)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to get referral info", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Referral info fetched", gin.H{
			"id":         referral.ID,
			"uses_count": referral.UsesCount,
		})
	}
}
