package companies

import (
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/response"
	"founders-toolkit-api/models"
	"net/http"

	"github.com/gin-gonic/gin"
)

func GetCompanyAgents(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")

		agents, err := db.GetCompanyAgentsByCompanyID(companyID, user.ID)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to fetch company agents", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Company agents fetched successfully", agents)
	}
}

func UpdateCompanyAgentStatus(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")
		agentID := c.Param("agentId")

		var body struct {
			Status string `json:"status" binding:"required"`
		}

		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		validStatuses := map[string]bool{"active": true, "sleeping": true, "deactive": true}
		if !validStatuses[body.Status] {
			response.Respond(c, http.StatusBadRequest, "Invalid status. Must be one of: active, sleeping, deactive", nil)
			return
		}

		if err := db.UpdateCompanyAgentStatus(agentID, companyID, user.ID, body.Status); err != nil {
			response.Respond(c, http.StatusNotFound, "Agent not found", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Agent status updated successfully", nil)
	}
}
