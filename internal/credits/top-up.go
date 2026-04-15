package credits

import (
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/models"
	"net/http"

	"github.com/gin-gonic/gin"
)

type TopUpRequestBody struct {
	Amount float64 `json:"amount" binding:"required,gt=0"`
}

func SaveTopUpRequest(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		var body TopUpRequestBody
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		req := &models.TopUpRequest{
			UserID: user.ID,
			Amount: body.Amount,
		}

		if err := db.UpsertTopUpRequest(req); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save top-up request"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"message": "top-up request saved"})
	}
}
