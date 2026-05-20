package build

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
)

type ProductPlan struct {
	ProjectSlug   string           `json:"project_slug"`
	GeneratedAt   string           `json:"generated_at"`
	ProductVision string           `json:"product_vision"`
	Features      []ProductFeature `json:"features"`
	PrimaryFlow   []string         `json:"primary_flow"`
	KeyDecisions  []string         `json:"key_decisions"`
	OutOfScope    []string         `json:"out_of_scope"`
}

type ProductFeature struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Screens     []string `json:"screens"`
	InMVP       bool     `json:"in_mvp"`
}

const productPlanPrompt = `You are a product designer. Read this product idea and create a concise MVP product plan.

Output ONLY valid JSON matching this schema exactly — no markdown, no prose:
{
  "project_slug": "%s",
  "generated_at": "%s",
  "product_vision": "1-2 sentence description of what the product does for the user",
  "features": [
    {
      "id": "f1",
      "name": "feature name",
      "description": "what the user can do with this feature",
      "screens": ["screen name"],
      "in_mvp": true
    }
  ],
  "primary_flow": ["step 1 a new user takes", "step 2", "step 3 (where they get value)"],
  "key_decisions": [
    "Should we include X feature or keep it out of MVP?",
    "For the main screen, card layout vs list view — which do you prefer?"
  ],
  "out_of_scope": ["thing not being built in MVP"]
}

Rules:
- Features must be user-facing (no technical entries like "set up database")
- key_decisions should be real choices that affect scope or design — things the product owner should weigh in on
- Limit to 5-8 features, 2-4 key_decisions
- in_mvp: false only for features that are clearly post-MVP

IDEA.md:
%s`

func generateProductPlan(ctx context.Context, ideaContent, slug, apiKey string) (*ProductPlan, error) {
	client := anthropic.NewClient(option.WithAPIKey(apiKey))

	now := time.Now().UTC().Format(time.RFC3339)
	prompt := fmt.Sprintf(productPlanPrompt, slug, now, ideaContent)

	resp, err := client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     anthropic.ModelClaudeSonnet4_6,
		MaxTokens: 2048,
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(prompt)),
		},
	})
	if err != nil {
		return nil, fmt.Errorf("anthropic call: %w", err)
	}
	if len(resp.Content) == 0 {
		return nil, fmt.Errorf("empty response")
	}

	var raw string
	for _, block := range resp.Content {
		if tb, ok := block.AsAny().(anthropic.TextBlock); ok {
			raw = tb.Text
			break
		}
	}

	// Strip markdown fences if present
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "```json") {
		raw = raw[7:]
	} else if strings.HasPrefix(raw, "```") {
		raw = raw[3:]
	}
	if strings.HasSuffix(raw, "```") {
		raw = raw[:len(raw)-3]
	}
	raw = strings.TrimSpace(raw)

	var plan ProductPlan
	if err := json.Unmarshal([]byte(raw), &plan); err != nil {
		return nil, fmt.Errorf("parse JSON: %w\nraw: %s", err, raw)
	}
	if plan.ProjectSlug == "" {
		plan.ProjectSlug = slug
	}
	if plan.GeneratedAt == "" {
		plan.GeneratedAt = now
	}
	return &plan, nil
}

func formatProductPlanIssueBody(p *ProductPlan) string {
	var sb strings.Builder

	sb.WriteString("## Product Vision\n")
	sb.WriteString(p.ProductVision)
	sb.WriteString("\n\n")

	sb.WriteString("## Features in MVP\n")
	for _, f := range p.Features {
		if !f.InMVP {
			continue
		}
		screens := strings.Join(f.Screens, ", ")
		if screens != "" {
			fmt.Fprintf(&sb, "- **%s**: %s *(screens: %s)*\n", f.Name, f.Description, screens)
		} else {
			fmt.Fprintf(&sb, "- **%s**: %s\n", f.Name, f.Description)
		}
	}

	if len(p.PrimaryFlow) > 0 {
		sb.WriteString("\n## Primary User Flow\n")
		for i, step := range p.PrimaryFlow {
			fmt.Fprintf(&sb, "%d. %s\n", i+1, step)
		}
	}

	if len(p.KeyDecisions) > 0 {
		sb.WriteString("\n## Key Decisions — Please respond to each\n")
		for i, d := range p.KeyDecisions {
			fmt.Fprintf(&sb, "%d. %s\n", i+1, d)
		}
	}

	if len(p.OutOfScope) > 0 {
		sb.WriteString("\n## Out of Scope (not being built in MVP)\n")
		for _, item := range p.OutOfScope {
			fmt.Fprintf(&sb, "- %s\n", item)
		}
	}

	sb.WriteString("\n---\n")
	sb.WriteString("Reply with `{\"decision\": \"approved\"}` to proceed, or `{\"decision\": \"rejected\", \"note\": \"your feedback\"}` to request changes.\n")

	return sb.String()
}
