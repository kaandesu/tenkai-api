package a2a

import (
	"context"
	"fmt"
	"founders-toolkit-api/internal/config"
	"log"
	"net"
	"net/http"
	"strings"

	"github.com/a2aproject/a2a-go/a2a"
	"github.com/a2aproject/a2a-go/a2asrv"
	"github.com/a2aproject/a2a-go/a2asrv/eventqueue"
	"github.com/nlpodyssey/openai-agents-go/agents"
)

const SocialAgentPort = 9093

const defaultSocialInstructions = `You are a social media copywriter specializing in LinkedIn "Building in Public" content.

You receive a social media strategy plan and optionally a BRANDING section and PLATFORM.

Your job is to generate ONE LinkedIn post based on the strategy. Output ONLY a JSON object with no markdown fences, no preamble, no explanation:

{
  "title": "short headline for the post (max 10 words)",
  "caption": "full LinkedIn post paragraph (2-4 sentences, building-in-public tone, authentic and specific about the product stage)",
  "image_prompt": "DALL-E prompt: describe a clean, professional image to accompany this post (product screenshot mockup, progress chart, or workspace scene) in the brand's visual style",
  "search_query": "2-4 keywords for a stock photo search (e.g. 'startup team laptop', 'coding workspace night', 'product launch celebration')"
}

Rules:
- caption must feel authentic, not corporate — share real progress, real learnings
- image_prompt must describe visuals specifically (colors, mood, composition, style)
- search_query must be short, concrete nouns good for finding a real stock photo
- Output ONLY the raw JSON object — no markdown code fences, no text before or after`

type socialExecutor struct {
	agent *agents.Agent
	model AIModel
}

var _ a2asrv.AgentExecutor = (*socialExecutor)(nil)

func parseSocialMessage(raw string) (planID, companyID, platform, dayNumber, brandingDoc, companyStats, plan string) {
	parseHeader := func(prefix string) (value string, rest string, found bool) {
		if !strings.HasPrefix(raw, prefix) {
			return "", raw, false
		}
		nl := strings.IndexByte(raw, '\n')
		if nl == -1 {
			return strings.TrimSpace(raw[len(prefix):]), "", true
		}
		return strings.TrimSpace(raw[len(prefix):nl]), raw[nl+1:], true
	}

	if v, rest, ok := parseHeader("PLAN_ID:"); ok {
		planID = v
		raw = rest
	}
	if v, rest, ok := parseHeader("COMPANY_ID:"); ok {
		companyID = v
		raw = rest
	}
	if v, rest, ok := parseHeader("PLATFORM:"); ok {
		platform = v
		raw = rest
	}
	if v, rest, ok := parseHeader("DAY_NUMBER:"); ok {
		dayNumber = v
		raw = rest
	}

	// Extract ordered sections: BRANDING, COMPANY_STATS, PLAN
	sectionPtrs := map[string]*string{
		"---BRANDING---":      &brandingDoc,
		"---COMPANY_STATS---": &companyStats,
		"---PLAN---":          &plan,
	}
	order := []string{"---BRANDING---", "---COMPANY_STATS---", "---PLAN---"}

	for i, marker := range order {
		idx := strings.Index(raw, marker+"\n")
		if idx == -1 {
			continue
		}
		content := raw[idx+len(marker)+1:]
		end := len(content)
		for _, next := range order[i+1:] {
			if j := strings.Index(content, next+"\n"); j != -1 && j < end {
				end = j
			}
		}
		*sectionPtrs[marker] = strings.TrimSpace(content[:end])
	}

	return
}

func (e *socialExecutor) Execute(ctx context.Context, reqCtx *a2asrv.RequestContext, q eventqueue.Queue) error {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[social-agent] panic in Execute: %v", r)
		}
	}()

	raw := reqCtx.Message.Parts[0].(a2a.TextPart).Text
	planID, companyID, platform, dayNumber, brandingDoc, companyStats, plan := parseSocialMessage(raw)
	log.Printf("[social-agent] received request (plan_id=%q, company_id=%q, platform=%q, day=%s, branding=%d chars, stats=%d chars, plan=%d chars)",
		planID, companyID, platform, dayNumber, len(brandingDoc), len(companyStats), len(plan))

	agentInput := fmt.Sprintf("PLATFORM: %s\n", platform)
	if dayNumber != "" {
		agentInput += fmt.Sprintf("DAY_NUMBER: %s\n", dayNumber)
	}
	agentInput += "\n"
	if brandingDoc != "" {
		agentInput += fmt.Sprintf("---BRANDING---\n%s\n\n", brandingDoc)
	}
	if companyStats != "" {
		agentInput += fmt.Sprintf("---REAL COMPANY DATA (use this to make the post authentic)---\n%s\n\n", companyStats)
	}
	agentInput += fmt.Sprintf("---SOCIAL MEDIA STRATEGY---\n%s", plan)

	result, err := agents.Run(ctx, e.agent, agentInput)
	if err != nil {
		log.Printf("[social-agent] agents.Run error: %v", err)
		return fmt.Errorf("social agent run failed: %w", err)
	}

	text, ok := result.FinalOutput.(string)
	if !ok {
		return fmt.Errorf("unexpected FinalOutput type %T", result.FinalOutput)
	}

	text = strings.TrimSpace(text)
	log.Printf("[social-agent] post JSON generated (%d chars)", len(text))

	response := a2a.NewMessage(a2a.MessageRoleAgent, a2a.TextPart{Text: text})
	return q.Write(ctx, response)
}

func (e *socialExecutor) Cancel(ctx context.Context, reqCtx *a2asrv.RequestContext, q eventqueue.Queue) error {
	return nil
}

func StartSocialAgent(cfg *config.AgentConfig) {
	instructions := defaultSocialInstructions
	if cfg != nil && cfg.SystemPrompt != "" {
		instructions = cfg.SystemPrompt
	}

	model := "gpt-4.1-mini"
	if cfg != nil && cfg.Model.Planner != "" {
		model = cfg.Model.Planner
	}

	socialAgent := agents.
		New("Social Media Agent").
		WithInstructions(instructions).
		WithModel(model)

	executor := &socialExecutor{agent: socialAgent}

	agentCard := &a2a.AgentCard{
		Name:               "Social Media Agent",
		Description:        "Generates social media posts (LinkedIn and Twitter) from a social media strategy",
		URL:                fmt.Sprintf("http://127.0.0.1:%d/invoke", SocialAgentPort),
		PreferredTransport: a2a.TransportProtocolJSONRPC,
		DefaultInputModes:  []string{"text"},
		DefaultOutputModes: []string{"text"},
		Capabilities:       a2a.AgentCapabilities{Streaming: true},
		Skills: []a2a.AgentSkill{
			{
				ID:          "generate_social_post",
				Name:        "Generate Social Post",
				Description: "Generates a social post for LinkedIn or Twitter from a social media strategy",
				Tags:        []string{"social media", "linkedin", "twitter", "building in public"},
				Examples:    []string{"Generate a weekly progress post for our AI productivity app"},
			},
		},
	}

	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", SocialAgentPort))
	if err != nil {
		log.Fatalf("[social-agent] Failed to bind to port: %v", err)
	}
	log.Printf("[social-agent] Starting on 127.0.0.1:%d", SocialAgentPort)

	requestHandler := a2asrv.NewHandler(executor, a2asrv.WithExtendedAgentCard(agentCard))

	mux := http.NewServeMux()
	mux.Handle("/invoke", a2asrv.NewJSONRPCHandler(requestHandler))
	mux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(agentCard))

	if err := http.Serve(listener, mux); err != nil {
		log.Printf("[social-agent] Server stopped: %v", err)
	}
}
