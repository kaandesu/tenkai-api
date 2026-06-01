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
	"github.com/google/uuid"
)

func CallOrchestrator(planType, idea, brandingDoc string) (string, error) {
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

	var input string
	if brandingDoc != "" {
		input = fmt.Sprintf("PLAN_TYPE:%s\n---BRANDING---\n%s\n---CONTEXT---\n%s", planType, brandingDoc, idea)
		log.Printf("[a2a] sending plan_type=%s + branding doc (%d chars) to orchestrator", planType, len(input))
	} else {
		input = fmt.Sprintf("PLAN_TYPE:%s\n---CONTEXT---\n%s", planType, idea)
		log.Printf("[a2a] sending plan_type=%s + context only to orchestrator", planType)
	}

	msg := a2a.NewMessage(a2a.MessageRoleUser, a2a.TextPart{Text: input})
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

func CallSocialAgent(planID, plan, brandingDoc, companyStats, companyID, platform, dayNumber string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	baseURL := fmt.Sprintf("http://127.0.0.1:%d", SocialAgentPort)
	log.Printf("[a2a] resolving social agent card at %s", baseURL)

	card, err := agentcard.DefaultResolver.Resolve(ctx, baseURL)
	if err != nil {
		return "", fmt.Errorf("resolve social agent card: %w", err)
	}

	httpClient := &http.Client{Timeout: 10 * time.Minute}
	client, err := a2aclient.NewFromCard(ctx, card, a2aclient.WithJSONRPCTransport(httpClient))
	if err != nil {
		return "", fmt.Errorf("create social agent client: %w", err)
	}

	input := fmt.Sprintf("PLAN_ID:%s\nCOMPANY_ID:%s\nPLATFORM:%s\n", planID, companyID, platform)
	if dayNumber != "" {
		input += fmt.Sprintf("DAY_NUMBER:%s\n", dayNumber)
	}
	if brandingDoc != "" {
		input += fmt.Sprintf("---BRANDING---\n%s\n", brandingDoc)
	}
	if companyStats != "" {
		input += fmt.Sprintf("---COMPANY_STATS---\n%s\n", companyStats)
	}
	input += fmt.Sprintf("---PLAN---\n%s", plan)

	log.Printf("[a2a] sending social post request (plan_id=%s, company_id=%s, platform=%s, day=%s, %d chars total)", planID, companyID, platform, dayNumber, len(input))

	msg := a2a.NewMessage(a2a.MessageRoleUser, a2a.TextPart{Text: input})
	resp, err := client.SendMessage(ctx, &a2a.MessageSendParams{Message: msg})
	if err != nil {
		return "", fmt.Errorf("send message to social agent: %w", err)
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

func CallTwitterAgent(planID, plan, brandingDoc, companyStats, companyID, platform, dayNumber string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	baseURL := fmt.Sprintf("http://127.0.0.1:%d", TwitterAgentPort)
	log.Printf("[a2a] resolving twitter agent card at %s", baseURL)

	card, err := agentcard.DefaultResolver.Resolve(ctx, baseURL)
	if err != nil {
		return "", fmt.Errorf("resolve twitter agent card: %w", err)
	}

	httpClient := &http.Client{Timeout: 10 * time.Minute}
	client, err := a2aclient.NewFromCard(ctx, card, a2aclient.WithJSONRPCTransport(httpClient))
	if err != nil {
		return "", fmt.Errorf("create twitter agent client: %w", err)
	}

	input := fmt.Sprintf("PLAN_ID:%s\nCOMPANY_ID:%s\nPLATFORM:%s\n", planID, companyID, platform)
	if dayNumber != "" {
		input += fmt.Sprintf("DAY_NUMBER:%s\n", dayNumber)
	}
	if brandingDoc != "" {
		input += fmt.Sprintf("---BRANDING---\n%s\n", brandingDoc)
	}
	if companyStats != "" {
		input += fmt.Sprintf("---COMPANY_STATS---\n%s\n", companyStats)
	}
	input += fmt.Sprintf("---PLAN---\n%s", plan)

	log.Printf("[a2a] sending twitter post request (plan_id=%s, company_id=%s, %d chars total)", planID, companyID, len(input))

	msg := a2a.NewMessage(a2a.MessageRoleUser, a2a.TextPart{Text: input})
	resp, err := client.SendMessage(ctx, &a2a.MessageSendParams{Message: msg})
	if err != nil {
		return "", fmt.Errorf("send message to twitter agent: %w", err)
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

// CallVideoAgent sends branding + company stats + campaign brief to the Video
// Agent and returns its raw JSON (caption, catchphrase, scenes, …).
//   - mvpURL              live deployed URL when one exists; pass "" otherwise.
//   - requestedScenes     ordered slot list the server has chosen — the agent
//                         only fills copy, never invents/reorders kinds.
//                         Each entry is e.g. "stock" or "glass_card[value_prop]".
//   - hasPublishedLanding hint that a published landing page exists for fallback.
func CallVideoAgent(companyID, brandingDoc, companyStats, brief, voice, mvpURL string, requestedScenes []string, hasPublishedLanding bool) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	baseURL := fmt.Sprintf("http://127.0.0.1:%d", VideoAgentPort)
	log.Printf("[a2a] resolving video agent card at %s", baseURL)

	card, err := agentcard.DefaultResolver.Resolve(ctx, baseURL)
	if err != nil {
		return "", fmt.Errorf("resolve video agent card: %w", err)
	}

	httpClient := &http.Client{Timeout: 10 * time.Minute}
	client, err := a2aclient.NewFromCard(ctx, card, a2aclient.WithJSONRPCTransport(httpClient))
	if err != nil {
		return "", fmt.Errorf("create video agent client: %w", err)
	}

	input := fmt.Sprintf("COMPANY_ID:%s\nVARIATION_SEED:%s\n", companyID, uuid.New().String())
	if voice != "" {
		input += fmt.Sprintf("VOICE: %s\n", voice)
	}
	if mvpURL != "" {
		input += fmt.Sprintf("AVAILABLE_MVP_URL: %s\n", mvpURL)
	}
	if hasPublishedLanding {
		input += "HAS_PUBLISHED_LANDING: true\n"
	}
	if len(requestedScenes) > 0 {
		input += "REQUESTED_SCENES:\n"
		for i, s := range requestedScenes {
			input += fmt.Sprintf("  %d. %s\n", i+1, s)
		}
	}
	input += "\n"
	if brandingDoc != "" {
		input += fmt.Sprintf("---BRANDING---\n%s\n\n", brandingDoc)
	}
	if companyStats != "" {
		input += fmt.Sprintf("---REAL COMPANY DATA---\n%s\n\n", companyStats)
	}
	input += fmt.Sprintf("---CAMPAIGN BRIEF---\n%s", brief)

	log.Printf("[a2a] sending video request (company_id=%s, %d chars total)", companyID, len(input))

	msg := a2a.NewMessage(a2a.MessageRoleUser, a2a.TextPart{Text: input})
	resp, err := client.SendMessage(ctx, &a2a.MessageSendParams{Message: msg})
	if err != nil {
		return "", fmt.Errorf("send message to video agent: %w", err)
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

func CallFrontendAgent(planID, plan, designDoc, existingHTML, companyID string) (string, error) {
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

	_ = existingHTML

	// FIXME: cant see the existing html bro
	existingHTML = ""

	var input string
	if designDoc != "" && existingHTML != "" {
		input = fmt.Sprintf("PLAN_ID:%s\nCOMPANY_ID:%s\n---DESIGN_DOC---\n%s\n---PLAN---\n%s\n---EXISTING_HTML---\n%s", planID, companyID, designDoc, plan, existingHTML)
		log.Printf("[a2a] mode=update — sending plan + design doc + existing HTML (%d chars total) to frontend agent", len(input))
	} else if designDoc != "" {
		input = fmt.Sprintf("PLAN_ID:%s\nCOMPANY_ID:%s\n---DESIGN_DOC---\n%s\n---PLAN---\n%s", planID, companyID, designDoc, plan)
		log.Printf("[a2a] mode=create — sending plan + design doc (%d chars total) to frontend agent", len(input))
	} else if existingHTML != "" {
		input = fmt.Sprintf("PLAN_ID:%s\nCOMPANY_ID:%s\n%s\n---EXISTING_HTML---\n%s", planID, companyID, plan, existingHTML)
		log.Printf("[a2a] mode=update — sending plan + existing HTML (%d chars total) to frontend agent", len(input))
	} else {
		input = fmt.Sprintf("PLAN_ID:%s\nCOMPANY_ID:%s\n%s", planID, companyID, plan)
		log.Printf("[a2a] mode=create — sending plan only to frontend agent")
	}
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
