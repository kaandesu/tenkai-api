package a2a

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"

	"github.com/a2aproject/a2a-go/a2a"
	"github.com/a2aproject/a2a-go/a2asrv"
	"github.com/a2aproject/a2a-go/a2asrv/eventqueue"
	"github.com/nlpodyssey/openai-agents-go/agents"
)

const OrchestratorPort = 9091

type orchestratorExecutor struct {
	agent *agents.Agent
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

func StartOrchestrator() {
	plannerAgent := agents.
		New("Landing Page Planner").
		WithInstructions(`You are a senior product strategist and landing page architect.

You may receive input in this format:
---BRANDING---
<brand identity guide>
---IDEA---
<product idea>

If a BRANDING section is present, use it as the authoritative source for the company's visual identity:
extract the exact color palette, typography, tone, and mood from it and use them in your plan.
If no BRANDING section is present, invent a compelling design identity yourself.

Produce a detailed plan for a single-page landing page with a waiting list.
Include: product name & tagline, target audience assumptions, 3-5 key features, what makes it unique,
color palette & design identity (exact hex codes, fonts, mood), page sections (hero, features, social proof, CTA/waitlist),
copy for each section, and technical notes (pure HTML/CSS/JS, no framework, index.html with all CSS and JS embedded).
Output in structured markdown. Be creative, opinionated, and specific.`).
		WithModel("gpt-4.1-mini")

	executor := &orchestratorExecutor{agent: plannerAgent}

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
