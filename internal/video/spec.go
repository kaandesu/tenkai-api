package video

// Scene is one segment of the video. The "kind" decides what gets rendered:
//
//   stock         — Pexels portrait clip + scene.Text overlay (no pill/badge)
//   glass_card    — Pexels portrait clip + centered semi-transparent black
//                   card with real value-prop copy (variant decides layout)
//   split_screen  — two Pexels clips stacked vertically with top/bottom text
//   big_number    — full-frame HTML stat ("98%" / "10,000")
//   chapter       — full-frame chapter divider
//   comparison    — full-frame before/after card
//   mvp_mockup    — phone frame over a stock clip; the screen shows a live
//                   MVP screenshot OR (fallback) the last published landing
//                   page HTML rendered to PNG
//   roadmap       — full-frame vertical timeline
//
// Every field is optional; the renderer only uses what's relevant to the kind.
type Scene struct {
	Kind        string `json:"kind"`
	SearchQuery string `json:"search_query,omitempty"`
	Text        string `json:"text,omitempty"`

	// big_number
	Value   string `json:"value,omitempty"`
	Caption string `json:"caption,omitempty"`

	// chapter / shared
	Num   string `json:"num,omitempty"`
	Title string `json:"title,omitempty"`
	Sub   string `json:"sub,omitempty"`

	// comparison
	BeforeLabel string `json:"before_label,omitempty"`
	BeforeValue string `json:"before_value,omitempty"`
	AfterLabel  string `json:"after_label,omitempty"`
	AfterValue  string `json:"after_value,omitempty"`

	// mvp_mockup (Frame retained for backward-compat with existing specs but
	// the renderer always uses the phone frame now).
	Frame string `json:"frame,omitempty"`

	// roadmap
	Items []RoadmapItem `json:"items,omitempty"`

	// split_screen
	TopQuery    string `json:"top_query,omitempty"`
	TopText     string `json:"top_text,omitempty"`
	BottomQuery string `json:"bottom_query,omitempty"`
	BottomText  string `json:"bottom_text,omitempty"`

	// glass_card
	CardVariant string   `json:"card_variant,omitempty"` // "value_prop" | "stat" | "checklist" | "headline_sub"
	BgQuery     string   `json:"bg_query,omitempty"`     // Pexels query for the background clip
	Headline    string   `json:"headline,omitempty"`
	Body        string   `json:"body,omitempty"`     // long value-prop sentence (1-2 lines)
	StatValue   string   `json:"stat_value,omitempty"`
	StatLabel   string   `json:"stat_label,omitempty"`
	Bullets     []string `json:"bullets,omitempty"`
}

type RoadmapItem struct {
	Title string `json:"title"`
	Sub   string `json:"sub,omitempty"`
	Done  bool   `json:"done,omitempty"`
}

// Outro is the blurred end card.
type Outro struct {
	CompanyName string `json:"company_name"`
	Catchphrase string `json:"catchphrase"`
	Link        string `json:"link"`         // shown only if non-empty (i.e. a successful deployment)
	BrandColor  string `json:"brand_color"`  // hex e.g. "#FF7828"; default applied when empty
}

// Effects are optional AI-chosen render touches.
type Effects struct {
	Transitions    string `json:"transitions"`     // "cut" (default) or "xfade"
	TransitionKind string `json:"transition_kind"` // ffmpeg xfade name e.g. "fade","fadewhite","slideleft","wipeleft","circleopen"
	TransitionMs   int    `json:"transition_ms"`   // crossfade duration in ms (default 500)
}

// RenderSpec is the full instruction set stored in render_jobs.spec and consumed
// by the video-editor worker.
type RenderSpec struct {
	Scenes       []Scene `json:"scenes"`
	Outro        Outro   `json:"outro"`
	Music        string  `json:"music"`         // filename under assets/music/, empty = no music
	Width        int     `json:"width"`         // e.g. 1080
	Height       int     `json:"height"`        // e.g. 1920
	SceneSeconds float64      `json:"scene_seconds"` // duration of each scene card
	OutroSeconds float64      `json:"outro_seconds"` // duration of the blurred outro
	Effects      *Effects     `json:"effects,omitempty"`
	Intro        *IntroScene  `json:"intro,omitempty"`        // optional opening card prepended to scenes
	Composition  *Composition `json:"composition,omitempty"`  // optional full-video composition tricks
	MVPURL       string       `json:"mvp_url,omitempty"`      // available deployment / landing URL (mvp_mockup scenes use it)

	// PublishedLandingHTML is the raw HTML of the latest published landing page
	// for this company. Used as a fallback when MVPURL screenshot fails — the
	// worker writes it to a temp file and screenshots it locally.
	PublishedLandingHTML string `json:"published_landing_html,omitempty"`
}

// IntroScene is an optional opening card prepended before the stock scenes.
type IntroScene struct {
	Enabled bool   `json:"enabled"`
	Hook    string `json:"hook"`           // big text, e.g. "Day 47. We shipped X."
	Day     string `json:"day,omitempty"`  // optional small badge e.g. "DAY 47"
	Seconds float64 `json:"seconds,omitempty"`
}

// Composition holds full-video toggles. (The legacy Badge field is gone — the
// brand frame no longer renders a marketing badge.)
type Composition struct {
	BrandFrame bool `json:"brand_frame,omitempty"`
}

// AgentConcept is the JSON returned by the Video Agent.
type AgentConcept struct {
	Caption     string       `json:"caption"`
	Catchphrase string       `json:"catchphrase"`
	Scenes      []Scene      `json:"scenes"`
	Effects     *Effects     `json:"effects,omitempty"`
	Intro       *IntroScene  `json:"intro,omitempty"`
	Composition *Composition `json:"composition,omitempty"`
}
