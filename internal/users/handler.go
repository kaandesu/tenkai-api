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
