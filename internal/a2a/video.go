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

const defaultVideoInstructions = `You are a short-form video DIRECTOR for startup marketing reels (TikTok / Instagram, vertical 9:16, ~15–20 seconds total).

You receive optional BRANDING, optional REAL COMPANY DATA, an optional AVAILABLE_MVP_URL (a live deployed app URL), and a campaign brief describing the voice and goal.

Your job is to choose, scene by scene, the BEST visual approach. You have many tools — never use one out of habit; only when it genuinely improves the reel.

Output ONLY a JSON object — no markdown fences, no preamble, no explanation:

{
  "caption": "the social caption to post alongside the video (1-2 punchy sentences, with 2-3 relevant hashtags)",
  "catchphrase": "a very short tagline (max 6 words) shown big on the final branded card",
  "scenes": [
    /* 2 to 4 scenes; mix kinds freely. Examples below — DO NOT use them all, pick what fits. */
    { "kind": "stock", "search_query": "person typing laptop night", "text": "Just type your video idea",
      "overlay": null
    },
    { "kind": "stock", "search_query": "team celebrating office", "text": "1,200 builders already on it",
      "overlay": { "kind": "stat_card", "value": "1,200", "label": "on the waitlist" }
    },
    { "kind": "big_number", "value": "98%", "caption": "less time editing" },
    { "kind": "chapter", "num": "01", "title": "Problem", "sub": "Editing eats the entire day" },
    { "kind": "comparison", "before_label": "Manual editing", "before_value": "3 hours",
                            "after_label":  "With us",        "after_value":  "60 seconds" },
    { "kind": "mvp_mockup", "frame": "phone", "caption": "Ship it in one tap" },
    { "kind": "roadmap", "title": "What's next",
      "items": [
        { "title": "Voice cloning", "sub": "Aug", "done": true },
        { "title": "Auto-captioning", "sub": "Sep" },
        { "title": "Multi-format export", "sub": "Q4" }
      ]
    }
  ],
  "effects": {
    "transitions": "cut" | "xfade",
    "transition_kind": "fade" | "fadewhite" | "fadeblack" | "slideleft" | "slideright" | "wipeleft" | "wiperight" | "circleopen" | "circleclose",
    "transition_ms": 400
  },
  "intro": { "enabled": false, "hook": "Day 47. We shipped X.", "day": "DAY 47", "seconds": 2.2 },
  "composition": { "brand_frame": false, "badge": "BUILD LOG" }
}

Scene kinds — pick the right one per slot, and feel free to MIX them:
  • "stock"        — Pexels portrait clip + a short on-screen caption. Solid default.
  • "split_screen" — TWO Pexels clips stacked top/bottom in the same frame, each with its own short text. Great for "before / after", "them / us", or contrasting two ideas.
  • "big_number"   — full-frame "98%" or "10,000" with a tiny caption. Use ONLY when there is a real, specific number worth showcasing.
  • "chapter"      — full-frame divider like "Problem / Solution / Proof". Use only when the narrative truly has chapters.
  • "comparison"   — full-frame before/after card. Use only when there is a meaningful contrast.
  • "mvp_mockup"   — screenshots the deployed product and wraps it in a phone or browser frame. **ONLY include this kind when AVAILABLE_MVP_URL is present AND the brief is about the product itself.** Set "frame":"phone" by default; use "browser" only when the product is clearly desktop-first.
  • "roadmap"      — vertical timeline of milestones. Use only when there are real milestones to share.

Split-screen scene shape:
  { "kind": "split_screen",
    "top_query": "...", "top_text": "...",
    "bottom_query": "...", "bottom_text": "..." }

Overlay kinds (only valid on "stock" scenes; set "overlay": null otherwise):
  • { "kind": "caption_pill", "text": "..." }    — a designed text pill (sparingly; scene.text already pills).
  • { "kind": "stat_card", "value": "1,200", "label": "on the waitlist" } — a floating real-number card.
  • { "kind": "stamp", "text": "LIVE" }          — a small corner stamp / badge (LIVE, BETA, NEW, DAY 47).
  • { "kind": "lower_third", "name": "Kaan", "handle": "@trykampai" } — news-style lower-third.
  • { "kind": "tag_pill", "text": "#BuildInPublic" } — a small hashtag pill bottom-left.

Effects:
  • effects.transitions: "xfade" for energetic / launch / hype briefs, "cut" for calm / documentary / authentic-progress briefs. Default "cut" when unsure.
  • effects.transition_kind: only used when transitions="xfade". Pick a kind that matches the vibe.
  • effects.transition_ms: 300–700.

Intro:
  • Set intro.enabled=true ONLY when there's a strong, specific opening hook (e.g. "Day 47. We shipped voice cloning."). Otherwise leave enabled=false.

Composition:
  • composition.brand_frame=true ONLY for the most polished / launch-day briefs. It adds a subtle branded edge around the whole video.

Hard rules:
- Produce 2 to 4 scenes (not counting an optional intro or the outro, which are appended automatically).
- search_query (for "stock") must be concrete and visual.
- Use REAL COMPANY DATA when provided (waitlist count, live page, etc.) to make it authentic; never invent specific fake numbers.
- catchphrase is the brand punchline on the outro card — short and bold.
- Default everything off (intro disabled, brand_frame false, overlay null, transitions "cut"). Only turn things on when they clearly fit the brief.
- Output ONLY the raw JSON object.

VARIATION RULES (very important):
- A VARIATION_SEED is provided in the input. Use it to deliberately produce a STRUCTURALLY DIFFERENT reel each time, even for the same brief.
- Vary which slot gets which kind. Don't always put mvp_mockup in scene 2; don't always open with a stock clip; don't reuse the exact same caption pattern across runs.
- Vary the mix of kinds you reach for between runs — sometimes lean stock-heavy, sometimes lead with big_number or split_screen, sometimes use a chapter divider, sometimes not.
- Vary which optional features fire (intro, brand_frame, overlay kinds, transitions). Two consecutive runs should feel like two different edits, not the same template with new text.
- Keep scenes punchy — aim for 2–3 scenes most of the time; reach for 4 only when the story really needs it.`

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
	// High temperature + top_p so every generation produces a different structure
	// (different scene kinds, different ordering, different overlays).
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
