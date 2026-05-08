package companies

import (
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/response"
	"founders-toolkit-api/models"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

var validFeatures = map[string]bool{
	"onboard-existing":   true,
	"agent-integrations": true,
	"mobile-app":         true,
	"social-connections": true,
}

func SubmitNextFeatures(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			response.Respond(c, http.StatusBadRequest, "Invalid company ID", nil)
			return
		}

		var body struct {
			Features []string `json:"features" binding:"required"`
			Other    *string  `json:"other"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		for _, f := range body.Features {
			if !validFeatures[f] {
				response.Respond(c, http.StatusBadRequest, "Invalid feature: "+f, nil)
				return
			}
		}

		if body.Other != nil && len(*body.Other) > 200 {
			response.Respond(c, http.StatusBadRequest, "other must be at most 200 characters", nil)
			return
		}

		entry := &models.CompanyNextFeature{
			CompanyID: companyID,
			UserID:    user.ID,
			Features:  models.StringArray(body.Features),
			Other:     body.Other,
		}

		if err := db.CreateCompanyNextFeature(entry); err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to save feedback", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Feedback submitted", nil)
	}
}
