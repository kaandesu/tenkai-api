package supervisor

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
)

type Plan struct {
	ProjectSlug string      `json:"project_slug"`
	GeneratedAt string      `json:"generated_at"`
	Milestones  []Milestone `json:"milestones"`
}

type Milestone struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Owner        string   `json:"owner"`
	Deliverables []string `json:"deliverables"`
	DependsOn    []string `json:"depends_on"`
}

type MilestoneProgress struct {
	Status string `json:"status"` // "todo", "in-progress", "done", "blocked"
	Agent  string `json:"agent,omitempty"`
	Notes  string `json:"notes,omitempty"`
}

type Progress struct {
	CurrentMilestone string                       `json:"current_milestone"`
	Milestones       map[string]MilestoneProgress `json:"milestones"`
	BlockedOn        []string                     `json:"blocked_on"`
	LastUpdated      string                       `json:"last_updated"`
}

const planPrompt = `You are a senior software architect. Read the following project idea and create a build plan.

The project uses: HTML/CSS/JS frontend (Alpine.js, HTMX, Tailwind CDN) + Go backend (Gin + PocketBase).
There are two agents: "backend-agent" and "frontend-agent". Assign each milestone to exactly one owner.
Backend milestones should come before frontend milestones that depend on them.

IDEA.md contents:
%s

Project slug: %s

Respond with ONLY valid JSON matching this schema exactly:
{
  "project_slug": "%s",
  "generated_at": "ISO timestamp",
  "milestones": [
    {
      "id": "m1",
      "title": "Backend: Auth + schema + API routes",
      "owner": "backend-agent",
      "deliverables": [
        "users collection with role field",
        "Go/Gin auth middleware",
        "core API routes"
      ],
      "depends_on": []
    },
    {
      "id": "m2",
      "title": "Frontend: Auth + login flow",
      "owner": "frontend-agent",
      "deliverables": [
        "Login page functional",
        "Role-based routing"
      ],
      "depends_on": ["m1"]
    }
  ]
}`

func generatePlan(ctx context.Context, ideaContent, workspaceDir, slug, apiKey string) (*Plan, error) {
	client := anthropic.NewClient(option.WithAPIKey(apiKey))

	prompt := fmt.Sprintf(planPrompt, ideaContent, slug, slug)

	resp, err := client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     anthropic.ModelClaudeSonnet4_5,
		MaxTokens: 4096,
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(prompt)),
		},
	})
	if err != nil {
		return nil, fmt.Errorf("anthropic plan generation: %w", err)
	}
	if len(resp.Content) == 0 {
		return nil, fmt.Errorf("anthropic returned empty response")
	}

	var raw string
	for _, block := range resp.Content {
		if tb, ok := block.AsAny().(anthropic.TextBlock); ok {
			raw = tb.Text
			break
		}
	}

	// Strip markdown fences if present
	if len(raw) > 7 && raw[:7] == "```json" {
		raw = raw[7:]
		if idx := len(raw) - 3; idx > 0 && raw[idx:] == "```" {
			raw = raw[:idx]
		}
	}

	var plan Plan
	if err := json.Unmarshal([]byte(raw), &plan); err != nil {
		return nil, fmt.Errorf("parse plan JSON: %w\nraw: %s", err, raw)
	}
	if plan.ProjectSlug == "" {
		plan.ProjectSlug = slug
	}
	if plan.GeneratedAt == "" {
		plan.GeneratedAt = time.Now().UTC().Format(time.RFC3339)
	}

	planDir := filepath.Join(workspaceDir, ".plan")
	if err := os.MkdirAll(planDir, 0755); err != nil {
		return nil, fmt.Errorf("create .plan dir: %w", err)
	}

	planBytes, _ := json.MarshalIndent(plan, "", "  ")
	if err := os.WriteFile(filepath.Join(planDir, "plan.json"), planBytes, 0644); err != nil {
		return nil, fmt.Errorf("write plan.json: %w", err)
	}

	firstMilestone := ""
	milestoneMap := make(map[string]MilestoneProgress, len(plan.Milestones))
	for i, m := range plan.Milestones {
		if i == 0 {
			firstMilestone = m.ID
		}
		milestoneMap[m.ID] = MilestoneProgress{Status: "todo"}
	}

	progress := Progress{
		CurrentMilestone: firstMilestone,
		Milestones:       milestoneMap,
		BlockedOn:        []string{},
		LastUpdated:      time.Now().UTC().Format(time.RFC3339),
	}
	progressBytes, _ := json.MarshalIndent(progress, "", "  ")
	if err := os.WriteFile(filepath.Join(planDir, "progress.json"), progressBytes, 0644); err != nil {
		log.Printf("[planner] warning: could not write progress.json: %v", err)
	}

	return &plan, nil
}
