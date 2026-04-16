package marketplace

import (
	"errors"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/response"
	"founders-toolkit-api/models"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

func ListAgents(db *database.Service, agentCfg *config.AgentsConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		all, err := db.GetMarketplaceAgents(agentCfg)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to fetch marketplace agents", nil)
			return
		}
		var available []database.MarketplaceAgentResponse
		for _, a := range all {
			if a.Visible {
				available = append(available, a)
			}
		}
		if available == nil {
			available = []database.MarketplaceAgentResponse{}
		}
		response.Respond(c, http.StatusOK, "Marketplace agents fetched successfully", available)
	}
}

func HireAgent(db *database.Service, agentCfg *config.AgentsConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)
		agentID := c.Param("agentId")

		var body struct {
			CompanyID int64 `json:"company_id" binding:"required"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, "company_id is required", nil)
			return
		}

		a := agentCfg.FindAgentByID(agentID)
		if a == nil {
			response.Respond(c, http.StatusNotFound, "Agent not found", nil)
			return
		}

		companyIDStr := strconv.FormatInt(body.CompanyID, 10)
		if _, err := db.GetCompanyByID(companyIDStr, user.ID); err != nil {
			response.Respond(c, http.StatusForbidden, "Company not found", nil)
			return
		}

		agent, err := db.HireAgent(user.ID, body.CompanyID, a)
		if err != nil {
			if errors.Is(err, database.ErrAgentNotAvailable) {
				response.Respond(c, http.StatusForbidden, "Agent is not available for hire", nil)
				return
			}
			if errors.Is(err, database.ErrAlreadyHired) {
				response.Respond(c, http.StatusConflict, "Agent already on this company's team", nil)
				return
			}
			if errors.Is(err, database.ErrInsufficientCredits) {
				response.Respond(c, http.StatusPaymentRequired, "Insufficient credits", nil)
				return
			}
			response.Respond(c, http.StatusInternalServerError, "Failed to hire agent", nil)
			return
		}

		response.Respond(c, http.StatusCreated, "Agent hired successfully", agent)
	}
}
