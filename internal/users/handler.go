package users

import (
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/models"
	"net/http"

	"github.com/gin-gonic/gin"
)

func GetUserCredits(_ *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)
		c.JSON(http.StatusOK, gin.H{"credits": user.Credits})
	}
}

func GetMe(_ *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)
		c.JSON(http.StatusOK, gin.H{"user": gin.H{
			"id":       user.ID,
			"email":    user.Email,
			"invested": user.Invested,
		}})
	}
}

func ClaimInvestment(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		if err := db.ClaimInvestment(user.ID); err != nil {
			if err == database.ErrAlreadyInvested {
				c.JSON(http.StatusConflict, gin.H{"message": "Investment already claimed"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"message": "Failed to claim investment"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"message": "Investment claimed successfully"})
	}
}
