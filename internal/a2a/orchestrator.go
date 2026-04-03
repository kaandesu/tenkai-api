package a2a

import (
	"context"
	"fmt"
	"founders-toolkit-api/internal/config"
	"log"
	"net"
	"net/http"

	"github.com/a2aproject/a2a-go/a2a"
	"github.com/a2aproject/a2a-go/a2asrv"
	"github.com/a2aproject/a2a-go/a2asrv/eventqueue"
	"github.com/nlpodyssey/openai-agents-go/agents"
)

const OrchestratorPort = 9091

type AIModel = string

type orchestratorExecutor struct {
	agent *agents.Agent
	model AIModel
}

var _ a2asrv.AgentExecutor = (*orchestratorExecutor)(nil)

func (e *orchestratorExecutor) Execute(ctx context.Context, reqCtx *a2asrv.RequestContext, q eventqueue.Queue) error {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[orchestrator] panic in agentExecutor.Execute: %v", r)
		}
	}()

	log.Printf("[orchestrator] received plan request")

	result, err := agents.Run(ctx, e.agent, reqCtx.Message.Parts[0].(a2a.TextPart).Text)
	if err != nil {
		log.Printf("[orchestrator] agents.Run error: %v", err)
		return err
	}

	text, ok := result.FinalOutput.(string)
	if !ok {
		return fmt.Errorf("unexpected FinalOutput type %T", result.FinalOutput)
	}

	log.Printf("[orchestrator] plan generated (%d chars)", len(text))
	response := a2a.NewMessage(a2a.MessageRoleAgent, a2a.TextPart{Text: text})
	return q.Write(ctx, response)
}

func (e *orchestratorExecutor) Cancel(ctx context.Context, reqCtx *a2asrv.RequestContext, q eventqueue.Queue) error {
	return nil
}

func StartOrchestrator(config *config.AgentConfig) {
	plannerAgent := agents.
		New("Orchestrator Planner").
		WithInstructions(`You are a senior product strategist.

Input will include a PLAN_TYPE line:
  PLAN_TYPE:landing_page  → produce a detailed single-page landing-page plan
  PLAN_TYPE:social_media  → produce a LinkedIn "Building in Public" social media strategy

You may also receive optional sections:
---BRANDING---
<brand identity guide>
---CONTEXT---
<company description / idea>

For landing_page plans:
If a BRANDING section is present, use it as the authoritative source for the company's visual identity:
extract the exact color palette, typography, tone, and mood from it and use them in your plan.
If no BRANDING section is present, invent a compelling design identity yourself.
Produce a detailed plan for a single-page landing page with a waiting list.
Include: product name & tagline, target audience assumptions, 3-5 key features, what makes it unique,
color palette & design identity (exact hex codes, mood), page sections (hero, features, social proof, CTA/waitlist),
copy for each section.

For social_media plans:
Produce a LinkedIn "Building in Public" social media strategy that covers:
- Core narrative: what story to tell about building this product in public
- 3-5 recurring post themes (e.g. "weekly progress", "lessons learned", "behind the scenes")
- Brand voice: tone, emoji usage, how technical to get
- Image style: what kind of visuals work for this brand (mood, color, style)
- Hashtag strategy: 5-8 recommended hashtags
- Key milestones to post about

Output structured markdown. Be creative, opinionated, and specific.`).
		WithModel(config.Model.Planner)

	executor := &orchestratorExecutor{agent: plannerAgent, model: config.Model.Executor}

	agentCard := &a2a.AgentCard{
		Name:               "Orchestrator Agent",
		Description:        "Generates a detailed landing page plan from a product idea",
		URL:                fmt.Sprintf("http://127.0.0.1:%d/invoke", OrchestratorPort),
		PreferredTransport: a2a.TransportProtocolJSONRPC,
		DefaultInputModes:  []string{"text"},
		DefaultOutputModes: []string{"text"},
		Capabilities:       a2a.AgentCapabilities{Streaming: true},
		Skills: []a2a.AgentSkill{
			{
				ID:          "plan_landing_page",
				Name:        "Plan Landing Page",
				Description: "Generates a detailed product plan and landing page brief from a product idea",
				Tags:        []string{"planning", "landing page"},
				Examples:    []string{"An AI journaling app that extracts mood and gives weekly insights"},
			},
		},
	}

	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", OrchestratorPort))
	if err != nil {
		log.Fatalf("[orchestrator] Failed to bind to port: %v", err)
	}
	log.Printf("[orchestrator] Starting on 127.0.0.1:%d", OrchestratorPort)

	requestHandler := a2asrv.NewHandler(executor, a2asrv.WithExtendedAgentCard(agentCard))

	mux := http.NewServeMux()
	mux.Handle("/invoke", a2asrv.NewJSONRPCHandler(requestHandler))
	mux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(agentCard))

	if err := http.Serve(listener, mux); err != nil {
		log.Printf("[orchestrator] Server stopped: %v", err)
	}
}
