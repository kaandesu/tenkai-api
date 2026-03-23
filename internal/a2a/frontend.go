package a2a

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/a2aproject/a2a-go/a2a"
	"github.com/a2aproject/a2a-go/a2asrv"
	"github.com/a2aproject/a2a-go/a2asrv/eventqueue"
	"github.com/google/uuid"
	"github.com/nlpodyssey/openai-agents-go/agents"
)

const FrontendAgentPort = 9092

func promptsDir() string {
	if d := os.Getenv("PROMPTS_DIR"); d != "" {
		return d
	}
	return "./prompts"
}

func projectsDir() string {
	if d := os.Getenv("PROJECTS_DIR"); d != "" {
		return d
	}
	return "./projects"
}

func parseMessage(raw string) (planID, plan string) {
	if strings.HasPrefix(raw, "PLAN_ID:") {
		nl := strings.IndexByte(raw, '\n')
		if nl == -1 {
			return strings.TrimPrefix(raw, "PLAN_ID:"), ""
		}
		planID = strings.TrimSpace(raw[len("PLAN_ID:"):nl])
		plan = raw[nl+1:]
		return
	}
	return "", raw
}

func savePrompt(planID, prompt string) {
	if planID == "" {
		return
	}
	dir := filepath.Join(promptsDir(), planID)
	if err := os.MkdirAll(dir, 0755); err != nil {
		log.Printf("[frontend-agent] could not create prompts dir %s: %v", dir, err)
		return
	}
	path := filepath.Join(dir, "prompt.txt")
	if err := os.WriteFile(path, []byte(prompt), 0644); err != nil {
		log.Printf("[frontend-agent] could not save prompt: %v", err)
		return
	}
	log.Printf("[frontend-agent] saved derived prompt to %s", path)
}

// SanitizeHTML cleans up the raw content of index.html:
//  1. Strips markdown code fences (```html ... ```) if Claude wrapped the output
//  2. If the file has no real newlines but contains literal \n sequences, unescapes them
func SanitizeHTML(s string) string {
	s = strings.TrimSpace(s)

	if strings.HasPrefix(s, "```") {
		nl := strings.IndexByte(s, '\n')
		if nl != -1 {
			s = s[nl+1:]
		}
		if idx := strings.LastIndex(s, "```"); idx != -1 {
			s = s[:idx]
		}
		s = strings.TrimSpace(s)
	}

	if !strings.Contains(s, "\n") && strings.Contains(s, `\n`) {
		s = strings.ReplaceAll(s, `\n`, "\n")
		s = strings.ReplaceAll(s, `\"`, `"`)
		s = strings.ReplaceAll(s, `\\`, `\`)
	}

	return s
}

// RunClaudeFromFile reads a prompt from the given file path and runs claude with it.
func RunClaudeFromFile(promptFilePath string) (string, error) {
	promptBytes, err := os.ReadFile(promptFilePath)
	if err != nil {
		return "", fmt.Errorf("read prompt file: %w", err)
	}
	return runClaude(string(promptBytes))
}

func runClaude(claudePrompt string) (string, error) {
	id := uuid.New().String()
	dir := filepath.Join(projectsDir(), id)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", fmt.Errorf("failed to create project dir: %w", err)
	}

	cmd := exec.Command("claude", "--dangerously-skip-permissions", "-p", claudePrompt)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		log.Printf("[frontend-agent] claude output: %s", string(output))
		return "", fmt.Errorf("claude command failed: %w", err)
	}
	log.Printf("[frontend-agent] claude finished (%d bytes output)", len(output))

	indexPath := filepath.Join(dir, "index.html")
	htmlBytes, err := os.ReadFile(indexPath)
	if err != nil {
		return "", fmt.Errorf("failed to read index.html: %w", err)
	}
	html := SanitizeHTML(string(htmlBytes))
	log.Printf("[frontend-agent] index.html sanitized (%d bytes)", len(html))
	return html, nil
}

type frontendExecutor struct {
	promptAgent *agents.Agent
}

var _ a2asrv.AgentExecutor = (*frontendExecutor)(nil)

func (e *frontendExecutor) Execute(ctx context.Context, reqCtx *a2asrv.RequestContext, q eventqueue.Queue) error {
	raw := reqCtx.Message.Parts[0].(a2a.TextPart).Text
	planID, plan := parseMessage(raw)
	log.Printf("[frontend-agent] received plan (id=%q, %d chars)", planID, len(plan))

	defer func() {
		if r := recover(); r != nil {
			log.Printf("[frontend-agent] panic: %v", r)
		}
	}()

	result, err := agents.Run(ctx, e.promptAgent, plan)
	if err != nil {
		return fmt.Errorf("prompt agent failed: %w", err)
	}
	claudePrompt, ok := result.FinalOutput.(string)
	if !ok {
		return fmt.Errorf("unexpected output type %T", result.FinalOutput)
	}
	log.Printf("[frontend-agent] derived Claude Code prompt (%d chars)", len(claudePrompt))

	savePrompt(planID, claudePrompt)

	html, err := runClaude(claudePrompt)
	if err != nil {
		return err
	}

	response := a2a.NewMessage(a2a.MessageRoleAgent, a2a.TextPart{Text: html})
	return q.Write(ctx, response)
}

func (e *frontendExecutor) Cancel(ctx context.Context, reqCtx *a2asrv.RequestContext, q eventqueue.Queue) error {
	return nil
}

func StartFrontendAgent() {
	promptAgent := agents.
		New("Frontend Prompt Architect").
		WithInstructions(`You are an expert frontend engineer and Claude Code prompt writer.
Given a detailed landing page plan (product name, features, design identity, sections, copy),
produce a precise, self-contained prompt for Claude Code to implement it.

The prompt must instruct Claude Code to:
- Create ONE file only: index.html
- Embed ALL CSS and JavaScript inside index.html — no external files, no CDN, no imports
- Build a stunning, modern, production-quality landing page
- ALWAYS include a waiting list section with a prominent CTA button
- The waiting list button MUST open a beautiful modal dialog overlay containing a form with:
    - Name field (required)
    - Email field (required, validated)
    - A submit button
    - A close/X button
    - A success state shown after submission (no page reload)
  The modal must be fully implemented in pure JavaScript (open, close, validation, success)
- Use the exact design identity from the plan (exact hex colors, font choices, overall mood)
- Implement every page section from the plan in order
- Use the exact copy/text from the plan for all headings and body text
- The page must be responsive (mobile + desktop)
- No frameworks, no library dependencies — pure HTML/CSS/JS only

Be extremely specific about the design: include exact hex codes, font stacks, spacing, and animations.
Output ONLY the prompt text for Claude Code — no preamble, no explanation, no markdown fences.`).
		WithModel("gpt-4.1-mini")

	executor := &frontendExecutor{promptAgent: promptAgent}

	agentCard := &a2a.AgentCard{
		Name:               "Frontend Agent",
		Description:        "Converts a landing page plan into a production-ready index.html using Claude Code",
		URL:                fmt.Sprintf("http://127.0.0.1:%d/invoke", FrontendAgentPort),
		PreferredTransport: a2a.TransportProtocolJSONRPC,
		DefaultInputModes:  []string{"text"},
		DefaultOutputModes: []string{"text"},
		Capabilities:       a2a.AgentCapabilities{Streaming: true},
		Skills: []a2a.AgentSkill{
			{
				ID:          "build_landing_page",
				Name:        "Build Landing Page",
				Description: "Takes a landing page plan and returns the complete index.html content with a waiting list modal",
				Tags:        []string{"frontend", "landing page", "claude code"},
				Examples:    []string{"# Product Plan\n## Hero\n..."},
			},
		},
	}

	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", FrontendAgentPort))
	if err != nil {
		log.Fatalf("[frontend-agent] Failed to bind to port: %v", err)
	}
	log.Printf("[frontend-agent] Starting on 127.0.0.1:%d", FrontendAgentPort)

	requestHandler := a2asrv.NewHandler(executor, a2asrv.WithExtendedAgentCard(agentCard))

	mux := http.NewServeMux()
	mux.Handle("/invoke", a2asrv.NewJSONRPCHandler(requestHandler))
	mux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(agentCard))

	if err := http.Serve(listener, mux); err != nil {
		log.Printf("[frontend-agent] Server stopped: %v", err)
	}
}
