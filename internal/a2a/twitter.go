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

const TwitterAgentPort = 9094

type twitterExecutor struct {
	agent *agents.Agent
	model AIModel
}

var _ a2asrv.AgentExecutor = (*twitterExecutor)(nil)

func parseTwitterMessage(raw string) (planID, companyID, platform, dayNumber, brandingDoc, companyStats, plan string) {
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
	sections := map[string]*string{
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
		// Find the start of the next section
		end := len(content)
		for _, next := range order[i+1:] {
			if j := strings.Index(content, next+"\n"); j != -1 && j < end {
				end = j
			}
		}
		*sections[marker] = strings.TrimSpace(content[:end])
	}

	return
}

func (e *twitterExecutor) Execute(ctx context.Context, reqCtx *a2asrv.RequestContext, q eventqueue.Queue) error {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[twitter-agent] panic in Execute: %v", r)
		}
	}()

	raw := reqCtx.Message.Parts[0].(a2a.TextPart).Text
	planID, companyID, platform, dayNumber, brandingDoc, companyStats, plan := parseTwitterMessage(raw)
	log.Printf("[twitter-agent] received request (plan_id=%q, company_id=%q, platform=%q, day=%s, branding=%d chars, stats=%d chars, plan=%d chars)",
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
		agentInput += fmt.Sprintf("---REAL COMPANY DATA (use this to make the tweet authentic)---\n%s\n\n", companyStats)
	}
	agentInput += fmt.Sprintf("---SOCIAL MEDIA STRATEGY---\n%s", plan)

	result, err := agents.Run(ctx, e.agent, agentInput)
	if err != nil {
		log.Printf("[twitter-agent] agents.Run error: %v", err)
		return fmt.Errorf("twitter agent run failed: %w", err)
	}

	text, ok := result.FinalOutput.(string)
	if !ok {
		return fmt.Errorf("unexpected FinalOutput type %T", result.FinalOutput)
	}

	text = strings.TrimSpace(text)
	log.Printf("[twitter-agent] tweet JSON generated (%d chars)", len(text))

	response := a2a.NewMessage(a2a.MessageRoleAgent, a2a.TextPart{Text: text})
	return q.Write(ctx, response)
}

func (e *twitterExecutor) Cancel(ctx context.Context, reqCtx *a2asrv.RequestContext, q eventqueue.Queue) error {
	return nil
}

func StartTwitterAgent(cfg *config.AgentConfig) {
	if cfg == nil {
		log.Fatal("[twitter-agent] config is nil — check that 'Twitter Agent' is defined in agents.yaml")
	}

	systemPrompt := cfg.SystemPrompt
	if systemPrompt == "" {
		log.Fatal("[twitter-agent] system_prompt is empty in agents.yaml — please add a system_prompt for the Twitter Agent")
	}

	twitterAgent := agents.
		New("Twitter Agent").
		WithInstructions(systemPrompt).
		WithModel(cfg.Model.Planner)

	executor := &twitterExecutor{agent: twitterAgent, model: cfg.Model.Executor}

	agentCard := &a2a.AgentCard{
		Name:               "Twitter Agent",
		Description:        "Generates Build in Public tweets (Day N format) from a social media strategy",
		URL:                fmt.Sprintf("http://127.0.0.1:%d/invoke", TwitterAgentPort),
		PreferredTransport: a2a.TransportProtocolJSONRPC,
		DefaultInputModes:  []string{"text"},
		DefaultOutputModes: []string{"text"},
		Capabilities:       a2a.AgentCapabilities{Streaming: true},
		Skills: []a2a.AgentSkill{
			{
				ID:          "generate_tweet",
				Name:        "Generate Tweet",
				Description: "Generates a Build in Public tweet and Pexels search query from a social media strategy",
				Tags:        []string{"twitter", "x", "building in public", "tweet"},
				Examples:    []string{"Generate a Day 7 build-in-public tweet for our AI productivity app"},
			},
		},
	}

	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", TwitterAgentPort))
	if err != nil {
		log.Fatalf("[twitter-agent] Failed to bind to port: %v", err)
	}
	log.Printf("[twitter-agent] Starting on 127.0.0.1:%d", TwitterAgentPort)

	requestHandler := a2asrv.NewHandler(executor, a2asrv.WithExtendedAgentCard(agentCard))

	mux := http.NewServeMux()
	mux.Handle("/invoke", a2asrv.NewJSONRPCHandler(requestHandler))
	mux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(agentCard))

	if err := http.Serve(listener, mux); err != nil {
		log.Printf("[twitter-agent] Server stopped: %v", err)
	}
}
