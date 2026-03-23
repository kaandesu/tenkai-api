package a2a

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/a2aproject/a2a-go/a2a"
	"github.com/a2aproject/a2a-go/a2aclient"
	"github.com/a2aproject/a2a-go/a2aclient/agentcard"
)

func CallOrchestrator(idea string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

	baseURL := fmt.Sprintf("http://127.0.0.1:%d", OrchestratorPort)
	log.Printf("[a2a] resolving orchestrator card at %s", baseURL)

	card, err := agentcard.DefaultResolver.Resolve(ctx, baseURL)
	if err != nil {
		return "", fmt.Errorf("resolve orchestrator card: %w", err)
	}

	client, err := a2aclient.NewFromCard(ctx, card)
	if err != nil {
		return "", fmt.Errorf("create orchestrator client: %w", err)
	}

	msg := a2a.NewMessage(a2a.MessageRoleUser, a2a.TextPart{Text: idea})
	resp, err := client.SendMessage(ctx, &a2a.MessageSendParams{Message: msg})
	if err != nil {
		return "", fmt.Errorf("send message to orchestrator: %w", err)
	}

	switch v := resp.(type) {
	case *a2a.Message:
		if len(v.Parts) > 0 {
			if tp, ok := v.Parts[0].(a2a.TextPart); ok {
				return tp.Text, nil
			}
		}
	}
	return fmt.Sprintf("%+v", resp), nil
}

func CallFrontendAgent(planID, plan string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()

	baseURL := fmt.Sprintf("http://127.0.0.1:%d", FrontendAgentPort)
	log.Printf("[a2a] resolving frontend agent card at %s", baseURL)

	card, err := agentcard.DefaultResolver.Resolve(ctx, baseURL)
	if err != nil {
		return "", fmt.Errorf("resolve frontend agent card: %w", err)
	}

	httpClient := &http.Client{Timeout: 20 * time.Minute}
	client, err := a2aclient.NewFromCard(ctx, card, a2aclient.WithJSONRPCTransport(httpClient))
	if err != nil {
		return "", fmt.Errorf("create frontend agent client: %w", err)
	}

	input := fmt.Sprintf("PLAN_ID:%s\n%s", planID, plan)
	msg := a2a.NewMessage(a2a.MessageRoleUser, a2a.TextPart{Text: input})
	resp, err := client.SendMessage(ctx, &a2a.MessageSendParams{Message: msg})
	if err != nil {
		return "", fmt.Errorf("send message to frontend agent: %w", err)
	}

	switch v := resp.(type) {
	case *a2a.Message:
		if len(v.Parts) > 0 {
			if tp, ok := v.Parts[0].(a2a.TextPart); ok {
				return tp.Text, nil
			}
		}
	}
	return fmt.Sprintf("%+v", resp), nil
}
