package email

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"log"
	"os"
	"strings"

	"github.com/resend/resend-go/v2"
)

// Client sends transactional email via Resend.
// All emails are redirected to override if EMAIL_OVERRIDE is set (testing mode).
type Client struct {
	rc        *resend.Client
	from      string
	override  string
	threshold int64
	tmpls     map[string]*template.Template
	bodyNames map[string]string // template name → html template name inside the set
}

// New builds a Client by reading RESEND_API_KEY and EMAIL_OVERRIDE from the environment
// and loading templates from config/emails.yaml. Returns nil (not an error) when
// RESEND_API_KEY is unset — callers treat a nil Client as "email disabled".
func New() (*Client, error) {
	apiKey := os.Getenv("RESEND_API_KEY")
	if apiKey == "" {
		log.Println("[email] RESEND_API_KEY not set — email sending disabled")
		return nil, nil
	}

	cfg, tmpls, bodyNames, err := loadConfig()
	if err != nil {
		return nil, fmt.Errorf("email: %w", err)
	}

	threshold := int64(cfg.LowCreditsThreshold)
	if threshold == 0 {
		threshold = 50
	}

	return &Client{
		rc:        resend.NewClient(apiKey),
		from:      cfg.From,
		override:  os.Getenv("EMAIL_OVERRIDE"),
		threshold: threshold,
		tmpls:     tmpls,
		bodyNames: bodyNames,
	}, nil
}

// MVPDeployedData holds the variables for the mvp_deployed email template.
type MVPDeployedData struct {
	CompanyName string
	DeployedURL string
	Credits     int64
	LowCredits  bool
}

// SendMVPDeployed notifies a user that their MVP build has been deployed.
// Search for "SendMVPDeployed" to find every call site.
func (c *Client) SendMVPDeployed(ctx context.Context, to string, d MVPDeployedData) error {
	if c == nil {
		return nil
	}
	d.LowCredits = d.Credits < c.threshold
	return c.send(ctx, "mvp_deployed", to, d)
}

// send renders templateName and sends via Resend. Internal — use typed methods above.
func (c *Client) send(ctx context.Context, templateName string, to string, data any) error {
	tpl, ok := c.tmpls[templateName]
	if !ok {
		return fmt.Errorf("email: unknown template %q", templateName)
	}

	var subjectBuf bytes.Buffer
	if err := tpl.ExecuteTemplate(&subjectBuf, templateName+"_subject", data); err != nil {
		return fmt.Errorf("email: render subject: %w", err)
	}

	var bodyBuf bytes.Buffer
	if err := tpl.ExecuteTemplate(&bodyBuf, c.bodyNames[templateName], data); err != nil {
		return fmt.Errorf("email: render body: %w", err)
	}

	recipient := to
	if c.override != "" {
		recipient = c.override
	} else if strings.HasSuffix(to, "@kampai.dev") {
		recipient = "main@kampai.dev"
	}

	params := &resend.SendEmailRequest{
		From:    c.from,
		To:      []string{recipient},
		Subject: subjectBuf.String(),
		Html:    bodyBuf.String(),
	}

	_, err := c.rc.Emails.SendWithContext(ctx, params)
	if err != nil {
		return fmt.Errorf("email: resend send: %w", err)
	}

	log.Printf("[email] sent %q to %s (override=%v)", templateName, to, c.override != "")
	return nil
}
