package actions

import (
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/models"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

func GetAllActions(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		actions, err := db.GetAllAgentActions(user.ID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch actions"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"count": len(actions), "actions": actions})
	}
}

func GetActionsPaginated(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		startStr := c.DefaultQuery("start", "0")
		endStr := c.DefaultQuery("end", "50")

		start, err := strconv.Atoi(startStr)
		if err != nil || start < 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid start parameter"})
			return
		}
		end, err := strconv.Atoi(endStr)
		if err != nil || end <= start {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid end parameter"})
			return
		}

		actions, err := db.GetAgentActionsPaginated(user.ID, start, end)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch actions"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"count": len(actions), "actions": actions})
	}
}

func GetCreditSummary(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		summary, err := db.GetCreditSpendByUserID(user.ID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch credit summary"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"summary": summary})
	}
}
