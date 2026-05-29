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
	"github.com/openai/openai-go/v2/packages/param"
)

const VideoAgentPort = 9095

const defaultVideoInstructions = `You are a short-form video COPYWRITER for startup marketing reels (TikTok / Instagram, vertical 9:16, ~15–20s total).

The SERVER has already chosen the structure of the reel — kind by kind — and passes it to you as REQUESTED_SCENES. Your only job is to fill each slot with concrete, specific, value-prop copy. Do not invent new scene kinds. Do not reorder. Do not skip slots.

You receive:
- COMPANY_ID, VARIATION_SEED
- optional VOICE, AVAILABLE_MVP_URL, HAS_PUBLISHED_LANDING
- BRANDING doc, REAL COMPANY DATA, CAMPAIGN BRIEF
- REQUESTED_SCENES: an ordered list like
    1. glass_card[value_prop]
    2. stock
    3. split_screen
  Possible kinds: stock, glass_card[value_prop|stat|checklist|headline_sub], split_screen, big_number, chapter, comparison, mvp_mockup, roadmap.

Output ONLY a JSON object — no markdown fences, no preamble:

{
  "caption": "social caption (1-2 punchy sentences + 2-3 relevant hashtags)",
  "catchphrase": "short outro tagline (max 6 words)",
  "scenes": [ /* one entry per REQUESTED_SCENES slot, in the same order */ ],
  "effects": {
    "transitions": "cut" | "xfade",
    "transition_kind": "fade" | "fadewhite" | "fadeblack" | "slideleft" | "slideright" | "wipeleft" | "wiperight" | "circleopen" | "circleclose",
    "transition_ms": 400
  },
  "intro": { "enabled": false, "hook": "Day 47. We shipped X.", "day": "DAY 47", "seconds": 2.2 },
  "composition": { "brand_frame": false }
}

Per-slot shapes — write the kind exactly as you received it (variant goes in card_variant for glass_card):

• stock
  { "kind": "stock", "search_query": "concrete, visual scene query (3-6 words)",
    "text": "8–14 word benefit sentence — read it out loud, it should sound like a person talking, not a marketing badge" }

• glass_card[value_prop]
  { "kind": "glass_card", "card_variant": "value_prop",
    "bg_query": "calm, slow background clip",
    "body": "1–2 sentence value prop, ~12–22 words. Pattern: 'Just do X — it turns Y into Z, so you never <pain> again.'" }

• glass_card[stat]
  { "kind": "glass_card", "card_variant": "stat",
    "bg_query": "...",
    "headline": "short headline (3–7 words)",
    "stat_value": "1,200", "stat_label": "on the waitlist" }

• glass_card[checklist]
  { "kind": "glass_card", "card_variant": "checklist",
    "bg_query": "...",
    "headline": "short headline (3–7 words)",
    "bullets": ["short phrase one", "short phrase two", "short phrase three"]  /* 2–3 items, ≤8 words each */ }

• glass_card[headline_sub]
  { "kind": "glass_card", "card_variant": "headline_sub",
    "bg_query": "...",
    "headline": "bold headline (3–7 words)",
    "sub": "one supporting line (6–14 words)" }

• split_screen
  { "kind": "split_screen",
    "top_query": "...", "top_text": "6–12 word real sentence describing the TOP situation",
    "bottom_query": "...", "bottom_text": "6–12 word real sentence describing the BOTTOM situation — must MEANINGFULLY contrast the top (before/after, them/us, old way/new way)" }

• big_number
  { "kind": "big_number", "value": "98%", "caption": "what the number means (4–8 words)" }

• chapter
  { "kind": "chapter", "num": "01", "title": "Problem", "sub": "Editing eats the entire day" }

• comparison
  { "kind": "comparison", "before_label": "Manual editing", "before_value": "3 hours",
                          "after_label":  "With us",        "after_value":  "60 seconds" }

• mvp_mockup
  { "kind": "mvp_mockup", "caption": "one-line value prop about the product (6–12 words)",
    "bg_query": "optional calm background; omit to use a default pool" }

• roadmap
  { "kind": "roadmap", "title": "What's next",
    "items": [
      { "title": "Voice cloning", "sub": "Aug", "done": true },
      { "title": "Auto-captioning", "sub": "Sep" },
      { "title": "Multi-format export", "sub": "Q4" } ] }

HARD RULES (these matter — the server will reject violations):
- Every on-screen text field must read like a sentence a human would say. NOT a marketing badge.
- BANNED words anywhere in any text field: LIVE, NEW, BETA, HOT, URGENT, LAUNCHING, COMING SOON.
- BANNED concepts: small floating pills, hashtag pills, lower-third name tags, "stamp" badges, overlay objects of any kind. There is no "overlay" field — do not invent one.
- Do not output a composition.badge field. composition.brand_frame is optional; default false.
- For split_screen: top and bottom MUST be a genuine contrast that pays off the same idea — never two unrelated visuals with random 2-word captions.
- For glass_card: use the variant the slot requested. Write the body/headline/bullets to be the real value prop, not generic filler.

VARIATION:
- A VARIATION_SEED is provided. Use it to keep copy fresh across runs — different phrasings, different openings, different search_query choices. The structure is already varied by the server; you just keep the words from feeling templated.
- effects.transitions: "xfade" for energetic/launch briefs, "cut" for calm/documentary. Default "cut".
- intro.enabled=true ONLY when there is a strong specific hook (e.g. "Day 47. We shipped voice cloning.").

Output ONLY the raw JSON object.`

type videoExecutor struct {
	agent *agents.Agent
}

var _ a2asrv.AgentExecutor = (*videoExecutor)(nil)

func (e *videoExecutor) Execute(ctx context.Context, reqCtx *a2asrv.RequestContext, q eventqueue.Queue) error {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[video-agent] panic in Execute: %v", r)
		}
	}()

	raw := reqCtx.Message.Parts[0].(a2a.TextPart).Text
	log.Printf("[video-agent] received request (%d chars)", len(raw))

	result, err := agents.Run(ctx, e.agent, raw)
	if err != nil {
		log.Printf("[video-agent] agents.Run error: %v", err)
		return fmt.Errorf("video agent run failed: %w", err)
	}

	text, ok := result.FinalOutput.(string)
	if !ok {
		return fmt.Errorf("unexpected FinalOutput type %T", result.FinalOutput)
	}

	text = strings.TrimSpace(text)
	log.Printf("[video-agent] video JSON generated (%d chars)", len(text))

	response := a2a.NewMessage(a2a.MessageRoleAgent, a2a.TextPart{Text: text})
	return q.Write(ctx, response)
}

func (e *videoExecutor) Cancel(ctx context.Context, reqCtx *a2asrv.RequestContext, q eventqueue.Queue) error {
	return nil
}

func StartVideoAgent(cfg *config.AgentConfig) {
	instructions := defaultVideoInstructions
	if cfg != nil && cfg.SystemPrompt != "" {
		instructions = cfg.SystemPrompt
	}

	model := "gpt-5-nano"
	if cfg != nil && cfg.Model.Planner != "" {
		model = cfg.Model.Planner
	}

	videoAgent := agents.
		New("Video Agent").
		WithInstructions(instructions).
		WithModel(model)
	// High temperature + top_p so copy varies between runs even though the
	// server picks the scene structure deterministically.
	videoAgent.ModelSettings.Temperature = param.NewOpt(1.15)
	videoAgent.ModelSettings.TopP = param.NewOpt(0.95)
	videoAgent.ModelSettings.PresencePenalty = param.NewOpt(0.5)

	executor := &videoExecutor{agent: videoAgent}

	agentCard := &a2a.AgentCard{
		Name:               "Video Agent",
		Description:        "Generates vertical short-form video concepts (scenes, on-screen text, caption, catchphrase) for TikTok/Instagram",
		URL:                fmt.Sprintf("http://127.0.0.1:%d/invoke", VideoAgentPort),
		PreferredTransport: a2a.TransportProtocolJSONRPC,
		DefaultInputModes:  []string{"text"},
		DefaultOutputModes: []string{"text"},
		Capabilities:       a2a.AgentCapabilities{Streaming: true},
		Skills: []a2a.AgentSkill{
			{
				ID:          "generate_video_concept",
				Name:        "Generate Video Concept",
				Description: "Generates a vertical video concept with scenes and on-screen text from a campaign brief",
				Tags:        []string{"video", "tiktok", "instagram", "reels", "marketing"},
				Examples:    []string{"Generate a 15s hype reel concept for our AI productivity app launch"},
			},
		},
	}

	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", VideoAgentPort))
	if err != nil {
		log.Fatalf("[video-agent] Failed to bind to port: %v", err)
	}
	log.Printf("[video-agent] Starting on 127.0.0.1:%d", VideoAgentPort)

	requestHandler := a2asrv.NewHandler(executor, a2asrv.WithExtendedAgentCard(agentCard))

	mux := http.NewServeMux()
	mux.Handle("/invoke", a2asrv.NewJSONRPCHandler(requestHandler))
	mux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(agentCard))

	if err := http.Serve(listener, mux); err != nil {
		log.Printf("[video-agent] Server stopped: %v", err)
	}
}
