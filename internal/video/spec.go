package video

// Scene is one segment of the video. The "kind" decides what gets rendered:
//
//   stock         — Pexels portrait clip + optional caption pill + optional overlay
//   big_number    — full-frame HTML stat ("98%" / "10,000")
//   chapter       — full-frame chapter divider
//   comparison    — full-frame before/after card
//   mvp_mockup    — live MVP screenshot wrapped in a phone or browser frame
//   roadmap       — full-frame vertical timeline
//
// Every field is optional; the renderer only uses what's relevant to the kind.
type Scene struct {
	Kind        string `json:"kind"`
	SearchQuery string `json:"search_query,omitempty"`
	Text        string `json:"text,omitempty"`

	// Optional HTML overlay composited on top of a "stock" scene clip.
	Overlay *SceneOverlay `json:"overlay,omitempty"`

	// big_number
	Value   string `json:"value,omitempty"`
	Caption string `json:"caption,omitempty"`

	// chapter
	Num   string `json:"num,omitempty"`
	Title string `json:"title,omitempty"`
	Sub   string `json:"sub,omitempty"`

	// comparison
	BeforeLabel string `json:"before_label,omitempty"`
	BeforeValue string `json:"before_value,omitempty"`
	AfterLabel  string `json:"after_label,omitempty"`
	AfterValue  string `json:"after_value,omitempty"`

	// mvp_mockup
	Frame string `json:"frame,omitempty"` // "phone" or "browser"

	// roadmap
	Items []RoadmapItem `json:"items,omitempty"`

	// split_screen — two Pexels clips stacked vertically (1080x960 each).
	TopQuery    string `json:"top_query,omitempty"`
	TopText     string `json:"top_text,omitempty"`
	BottomQuery string `json:"bottom_query,omitempty"`
	BottomText  string `json:"bottom_text,omitempty"`
}

type SceneOverlay struct {
	// "caption_pill" | "stat_card" | "stamp" | "lower_third" | "tag_pill"
	Kind   string `json:"kind"`
	Text   string `json:"text,omitempty"`
	Value  string `json:"value,omitempty"`
	Label  string `json:"label,omitempty"`
	Name   string `json:"name,omitempty"`
	Handle string `json:"handle,omitempty"`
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
}

// IntroScene is an optional opening card prepended before the stock scenes.
type IntroScene struct {
	Enabled bool   `json:"enabled"`
	Hook    string `json:"hook"`           // big text, e.g. "Day 47. We shipped X."
	Day     string `json:"day,omitempty"`  // optional small badge e.g. "DAY 47"
	Seconds float64 `json:"seconds,omitempty"`
}

// Composition holds full-video toggles.
type Composition struct {
	BrandFrame bool   `json:"brand_frame,omitempty"`
	Badge      string `json:"badge,omitempty"` // small label in the brand frame top-left, e.g. "BUILD LOG"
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
