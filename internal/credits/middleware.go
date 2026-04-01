package credits

import (
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/models"
	"net/http"

	"github.com/gin-gonic/gin"
)

// Require returns a middleware that checks the authenticated user has enough
// credits for agentName's cost, deducts them atomically, then calls Next.
// If credits are insufficient the request is aborted with 402.
func Require(db *database.Service, agentCfg *config.AgentsConfig, agentName string) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		agent := agentCfg.FindAgent(agentName)
		if agent == nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent configuration not found"})
			c.Abort()
			return
		}

		cost := agent.Cost

		if user.Credits < int64(cost) {
			c.JSON(http.StatusPaymentRequired, gin.H{
				"error":     "insufficient credits",
				"required":  cost,
				"available": user.Credits,
			})
			c.Abort()
			return
		}

		// Atomically deduct — the WHERE credits >= ? prevents over-spending
		// even under concurrent requests.
		if err := db.DeductUserCredits(user.ID, cost); err != nil {
			c.JSON(http.StatusPaymentRequired, gin.H{
				"error":     "insufficient credits",
				"required":  cost,
				"available": user.Credits,
			})
			c.Abort()
			return
		}

		c.Next()
	}
}
