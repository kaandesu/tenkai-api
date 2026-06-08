package billing

import (
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/models"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

// ListPacks handles GET /billing/packs.
func ListPacks(appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"data": appCfg.Billing.Packs})
	}
}

// Checkout handles POST /billing/checkout {pack_id} — returns a Stripe URL.
func Checkout(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)
		var body struct {
			PackID string `json:"pack_id" binding:"required"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		var pack *config.CreditPack
		for i := range appCfg.Billing.Packs {
			if appCfg.Billing.Packs[i].ID == body.PackID {
				pack = &appCfg.Billing.Packs[i]
				break
			}
		}
		if pack == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "unknown pack"})
			return
		}
		url, err := createCheckoutSession(user.ID, *pack)
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": "could not start checkout: " + err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"url": url}})
	}
}

// GetBilling handles GET /billing/me — balance + recent transactions.
func GetBilling(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)
		// Re-read for a fresh balance.
		fresh, err := db.FindUserById(strconv.FormatInt(user.ID, 10))
		if err != nil {
			fresh = user
		}
		txns, _ := db.GetCreditTransactions(user.ID, 50, 0)
		c.JSON(http.StatusOK, gin.H{"data": gin.H{
			"credits":      fresh.Credits,
			"transactions": txns,
		}})
	}
}

// GetTransactions handles GET /billing/transactions?limit=&offset=.
func GetTransactions(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)
		limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
		offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
		if limit < 1 || limit > 200 {
			limit = 50
		}
		txns, err := db.GetCreditTransactions(user.ID, limit, offset)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load transactions"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"data": txns})
	}
}
