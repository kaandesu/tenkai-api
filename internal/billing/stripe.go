package billing

import (
	"fmt"
	"os"
	"strings"

	"founders-toolkit-api/internal/config"

	"github.com/stripe/stripe-go/v79"
	"github.com/stripe/stripe-go/v79/checkout/session"
)

func publicAppURL() string {
	if u := os.Getenv("PUBLIC_APP_URL"); u != "" {
		return strings.TrimRight(u, "/")
	}
	return "http://localhost:3000"
}

// createCheckoutSession builds a Stripe Checkout Session for a credit pack using
// inline price_data (no pre-made Price IDs needed). Returns the redirect URL.
func createCheckoutSession(userID int64, pack config.CreditPack) (string, error) {
	key := os.Getenv("STRIPE_SECRET_KEY")
	if key == "" {
		return "", fmt.Errorf("STRIPE_SECRET_KEY not set")
	}
	stripe.Key = key

	currency := pack.Currency
	if currency == "" {
		currency = "usd"
	}
	base := publicAppURL()

	params := &stripe.CheckoutSessionParams{
		Mode: stripe.String(string(stripe.CheckoutSessionModePayment)),
		LineItems: []*stripe.CheckoutSessionLineItemParams{
			{
				Quantity: stripe.Int64(1),
				PriceData: &stripe.CheckoutSessionLineItemPriceDataParams{
					Currency:   stripe.String(currency),
					UnitAmount: stripe.Int64(pack.PriceCents),
					ProductData: &stripe.CheckoutSessionLineItemPriceDataProductDataParams{
						Name: stripe.String(fmt.Sprintf("Tenkai %s — %d credits", pack.Name, pack.Credits)),
					},
				},
			},
		},
		SuccessURL: stripe.String(base + "/account?checkout=success"),
		CancelURL:  stripe.String(base + "/account?checkout=cancel"),
	}
	params.AddMetadata("user_id", fmt.Sprintf("%d", userID))
	params.AddMetadata("pack_id", pack.ID)
	params.AddMetadata("credits", fmt.Sprintf("%d", pack.Credits))

	sess, err := session.New(params)
	if err != nil {
		return "", err
	}
	return sess.URL, nil
}
