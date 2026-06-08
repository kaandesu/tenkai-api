package billing

import (
	"encoding/json"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/stripe/stripe-go/v79"
	"github.com/stripe/stripe-go/v79/webhook"
)

// Webhook handles POST /billing/webhook (public). Verifies the Stripe signature
// and, on checkout.session.completed, credits the user (idempotent on session id).
func Webhook(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		payload, err := io.ReadAll(c.Request.Body)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "read body"})
			return
		}

		secret := os.Getenv("STRIPE_WEBHOOK_SECRET")
		var event stripe.Event
		if secret != "" {
			event, err = webhook.ConstructEvent(payload, c.GetHeader("Stripe-Signature"), secret)
			if err != nil {
				log.Printf("[billing] webhook signature verify failed: %v", err)
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid signature"})
				return
			}
		} else {
			// No secret configured (local dev without `stripe listen`): parse unsigned.
			if err := json.Unmarshal(payload, &event); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "bad payload"})
				return
			}
			log.Printf("[billing] WARNING: STRIPE_WEBHOOK_SECRET unset — accepting unsigned webhook")
		}

		if event.Type != "checkout.session.completed" {
			c.JSON(http.StatusOK, gin.H{"received": true})
			return
		}

		var sess struct {
			ID            string            `json:"id"`
			PaymentStatus string            `json:"payment_status"`
			Metadata      map[string]string `json:"metadata"`
		}
		if err := json.Unmarshal(event.Data.Raw, &sess); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "bad session"})
			return
		}
		if sess.PaymentStatus != "paid" && sess.PaymentStatus != "" {
			c.JSON(http.StatusOK, gin.H{"received": true})
			return
		}

		userID, _ := strconv.ParseInt(sess.Metadata["user_id"], 10, 64)
		credits, _ := strconv.Atoi(sess.Metadata["credits"])
		if userID == 0 || credits <= 0 {
			log.Printf("[billing] webhook missing metadata: %+v", sess.Metadata)
			c.JSON(http.StatusOK, gin.H{"received": true})
			return
		}

		// Idempotent on the checkout session id (unique index on kind=stripe reference).
		if err := db.AddCredits(userID, credits, "stripe", sess.ID, nil); err != nil {
			log.Printf("[billing] AddCredits failed for user=%d session=%s: %v", userID, sess.ID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "credit grant failed"})
			return
		}
		log.Printf("[billing] credited user=%d +%d credits (session=%s)", userID, credits, sess.ID)
		c.JSON(http.StatusOK, gin.H{"received": true})
	}
}
