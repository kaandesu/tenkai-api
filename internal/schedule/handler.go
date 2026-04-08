package schedule

import (
	"encoding/json"
	"fmt"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/landing"
	"founders-toolkit-api/internal/social"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
)

// InternalAuth validates the X-Scheduler-Secret header against the SCHEDULER_SECRET env var.
func InternalAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		secret := os.Getenv("SCHEDULER_SECRET")
		if secret == "" || c.GetHeader("X-Scheduler-Secret") != secret {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
			c.Abort()
			return
		}
		c.Next()
	}
}

type runRequest struct {
	UserID    int64           `json:"user_id" binding:"required"`
	CompanyID int64           `json:"company_id" binding:"required"`
	AgentName string          `json:"agent_name" binding:"required"`
	Meta      json.RawMessage `json:"meta"`
}

// RunJob handles POST /internal/schedule/run — called by the scheduler service.
func RunJob(db *database.Service, agentCfg *config.AgentsConfig, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req runRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		user, err := db.FindUserById(fmt.Sprintf("%d", req.UserID))
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
			return
		}

		agent := agentCfg.FindAgent(req.AgentName)
		if agent == nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "unknown agent"})
			return
		}

		if user.Credits < int64(agent.Cost) {
			c.JSON(http.StatusPaymentRequired, gin.H{"error": "insufficient credits"})
			return
		}
		if err := db.DeductUserCredits(user.ID, agent.Cost); err != nil {
			c.JSON(http.StatusPaymentRequired, gin.H{"error": "insufficient credits"})
			return
		}

		var meta map[string]any
		if req.Meta != nil {
			_ = json.Unmarshal(req.Meta, &meta)
		}

		switch req.AgentName {
		case "Developer Agent":
			idea, _ := meta["idea"].(string)
			go landing.RunLandingPageGeneration(db, agentCfg, user.ID, req.CompanyID, idea)

		case "Social Media Agent":
			platform, _ := meta["platform"].(string)
			go social.RunSocialPostGeneration(db, agentCfg, appCfg, user.ID, req.CompanyID, platform)

		default:
			c.JSON(http.StatusBadRequest, gin.H{"error": "agent does not support scheduled runs"})
			return
		}

		c.JSON(http.StatusAccepted, gin.H{"status": "dispatched"})
	}
}
