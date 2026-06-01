package campaigns

import (
	"encoding/json"
	"fmt"
	"founders-toolkit-api/internal/a2a"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/twitter"
	"founders-toolkit-api/internal/video"
	"founders-toolkit-api/models"
	"log"
	"math/rand"
	"strings"

	"github.com/google/uuid"
)

// xfadeKinds is the full set of ffmpeg xfade transition names we trust.
var xfadeKinds = []string{
	"fade", "fadewhite", "fadeblack",
	"wipeleft", "wiperight", "wipeup", "wipedown",
	"slideleft", "slideright", "slideup", "slidedown",
	"circleopen", "circleclose",
	"smoothleft", "smoothright", "smoothup", "smoothdown",
	"diagtl", "diagtr", "diagbl", "diagbr",
	"pixelize", "radial", "hblur",
}

// sceneSlot is the server's pre-chosen plan for one scene of a reel. The
// agent gets handed a list of these and fills in the copy; it never picks
// kinds itself.
type sceneSlot struct {
	Kind    string // "stock" | "glass_card" | "split_screen" | "big_number" | "chapter" | "comparison" | "mvp_mockup" | "roadmap"
	Variant string // only set for glass_card: "value_prop" | "stat" | "checklist" | "headline_sub"
}

func (s sceneSlot) String() string {
	if s.Variant != "" {
		return fmt.Sprintf("%s[%s]", s.Kind, s.Variant)
	}
	return s.Kind
}

// sceneKindWeights drives the random pick. Higher = appears more often. The
// two workhorses (stock + glass_card) dominate; mvp_mockup is intentionally
// capped + further gated by a coin flip so it doesn't show up every reel.
var sceneKindWeights = []struct {
	Kind   string
	Weight int
}{
	{"stock", 4},
	{"glass_card", 4},
	{"split_screen", 2},
	{"big_number", 2},
	{"comparison", 2},
	{"chapter", 1},
	{"roadmap", 1},
}

var glassCardVariants = []struct {
	Name   string
	Weight int
}{
	{"value_prop", 4},
	{"headline_sub", 3},
	{"checklist", 2},
	{"stat", 2},
}

// pickSceneSlots returns 2–3 unique scene kinds in a deliberately varied
// order. mvp_mockup is added on top with ~1-in-3 odds when allowed, taking
// over one of the existing slots so total scene count stays bounded.
func pickSceneSlots(campaignID int64, allowMockup bool) []sceneSlot {
	rng := rand.New(rand.NewSource(nowSeed() ^ campaignID))

	count := 2
	if rng.Intn(3) > 0 { // 2 in 3 reels get 3 scenes
		count = 3
	}

	picked := make([]sceneSlot, 0, count)
	used := map[string]bool{}
	for len(picked) < count {
		k := weightedPick(rng, sceneKindWeights)
		if used[k] {
			continue
		}
		used[k] = true
		slot := sceneSlot{Kind: k}
		if k == "glass_card" {
			slot.Variant = pickGlassVariant(rng)
		}
		picked = append(picked, slot)
	}

	// mvp_mockup temporarily disabled — the phone-frame mockup looks bad right
	// now. Leaving the code in place so it's a one-line revert when we fix it.
	_ = allowMockup
	// if allowMockup && !used["mvp_mockup"] && rng.Intn(3) == 0 {
	// 	// Replace a random non-mvp slot rather than appending, to keep ≤3 scenes.
	// 	idx := rng.Intn(len(picked))
	// 	picked[idx] = sceneSlot{Kind: "mvp_mockup"}
	// }

	rng.Shuffle(len(picked), func(i, j int) { picked[i], picked[j] = picked[j], picked[i] })
	return picked
}

func pickGlassVariant(rng *rand.Rand) string {
	total := 0
	for _, v := range glassCardVariants {
		total += v.Weight
	}
	pick := rng.Intn(total)
	for _, v := range glassCardVariants {
		pick -= v.Weight
		if pick < 0 {
			return v.Name
		}
	}
	return glassCardVariants[0].Name
}

func weightedPick(rng *rand.Rand, options []struct {
	Kind   string
	Weight int
}) string {
	total := 0
	for _, o := range options {
		total += o.Weight
	}
	pick := rng.Intn(total)
	for _, o := range options {
		pick -= o.Weight
		if pick < 0 {
			return o.Kind
		}
	}
	return options[0].Kind
}

func nowSeed() int64 { return rand.Int63() ^ int64(uuid.New().ID()) }

// alignScenesToSlots forces the agent's scene list to match the server's plan.
// For each slot we look for a scene of the same kind in the agent output and
// copy its copy fields into a fresh Scene; if the agent didn't produce one we
// keep an empty Scene of that kind (the renderer will best-effort it). Any
// extra/unrequested scenes are dropped.
func alignScenesToSlots(agentScenes []video.Scene, slots []sceneSlot) []video.Scene {
	out := make([]video.Scene, len(slots))
	used := make([]bool, len(agentScenes))
	for i, slot := range slots {
		out[i] = video.Scene{Kind: slot.Kind}
		if slot.Kind == "glass_card" {
			out[i].CardVariant = slot.Variant
		}
		for j, s := range agentScenes {
			if used[j] {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(s.Kind), slot.Kind) {
				merged := s
				merged.Kind = slot.Kind
				if slot.Kind == "glass_card" {
					merged.CardVariant = slot.Variant
				}
				out[i] = merged
				used[j] = true
				break
			}
		}
	}
	return out
}

// shuffleEffects overrides the AI's transition pick with a server-side random
// choice. LLMs collapse to favorites (slideleft, slideright) no matter the
// temperature — this guarantees real variety per render. Also flips xfade →
// cut about 1/3 of the time so the OVERALL feel changes between runs.
func shuffleEffects(e *video.Effects) *video.Effects {
	if e == nil {
		e = &video.Effects{Transitions: "cut"}
	}
	// 1 in 3 runs: hard cuts, no transitions at all.
	if rand.Intn(3) == 0 {
		return &video.Effects{Transitions: "cut"}
	}
	// Otherwise: force xfade with a randomly chosen kind + random duration.
	return &video.Effects{
		Transitions:    "xfade",
		TransitionKind: xfadeKinds[rand.Intn(len(xfadeKinds))],
		TransitionMs:   300 + rand.Intn(401), // 300–700
	}
}

// stripFences removes ```json ... ``` wrappers some models add around JSON.
func stripFences(raw string) string {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "```") {
		if nl := strings.IndexByte(raw, '\n'); nl != -1 {
			raw = raw[nl+1:]
		}
		if idx := strings.LastIndex(raw, "```"); idx != -1 {
			raw = raw[:idx]
		}
	}
	return strings.TrimSpace(raw)
}

func platformsOf(c models.Campaign) []string {
	var platforms []string
	_ = json.Unmarshal(c.Platforms, &platforms)
	return platforms
}

// dispatchCampaign fans out generation across the campaign's platforms.
// Blocking — call in a goroutine.
func dispatchCampaign(db *database.Service, agentCfg *config.AgentsConfig, appCfg *config.AppConfig, userID, companyID int64, campaign models.Campaign) {
	companyIDStr := fmt.Sprintf("%d", companyID)

	defer func() {
		if r := recover(); r != nil {
			log.Printf("[campaigns] dispatch panic for campaign %d: %v", campaign.ID, r)
			_ = db.UpdateCampaign(fmt.Sprintf("%d", campaign.ID), companyIDStr, userID, map[string]any{"status": "ready"})
		}
	}()

	platforms := platformsOf(campaign)
	log.Printf("[campaigns] dispatching campaign %d, platforms=%v", campaign.ID, platforms)

	branding, stats := gatherContext(db, companyIDStr, userID)
	videoDone := false

	for _, p := range platforms {
		switch strings.ToLower(strings.TrimSpace(p)) {
		case "x", "twitter":
			// Live posting — existing pipeline, unchanged.
			go twitter.RunTwitterPostGeneration(db, agentCfg, appCfg, userID, companyID)
		case "linkedin":
			generateLinkedInArtifact(db, userID, companyID, campaign, branding, stats, companyIDStr)
		case "tiktok", "instagram":
			if videoDone {
				continue
			}
			videoDone = true
			enqueueVideo(db, userID, companyID, campaign, branding, stats, companyIDStr)
		}
	}

	_ = db.UpdateCampaign(fmt.Sprintf("%d", campaign.ID), companyIDStr, userID, map[string]any{"status": "ready"})
}

func generateLinkedInArtifact(db *database.Service, userID, companyID int64, campaign models.Campaign, branding, stats, companyIDStr string) {
	cid := campaign.ID
	artifact := &models.SocialArtifact{
		UserID:     userID,
		CompanyID:  companyID,
		CampaignID: &cid,
		Platform:   "linkedin",
		Type:       "text",
		Status:     "rendering",
	}
	if err := db.CreateSocialArtifact(artifact); err != nil {
		log.Printf("[campaigns] failed to create linkedin artifact: %v", err)
		return
	}

	planID := uuid.New().String()
	raw, err := a2a.CallSocialAgent(planID, campaign.Brief, branding, stats, companyIDStr, "linkedin", "")
	if err != nil {
		log.Printf("[campaigns] linkedin agent failed: %v", err)
		_ = db.UpdateSocialArtifact(artifact.ID, map[string]any{"status": "failed"})
		return
	}

	var parsed struct {
		Title   string `json:"title"`
		Caption string `json:"caption"`
	}
	if err := json.Unmarshal([]byte(stripFences(raw)), &parsed); err != nil {
		log.Printf("[campaigns] linkedin parse failed: %v (raw=%.200s)", err, raw)
		_ = db.UpdateSocialArtifact(artifact.ID, map[string]any{"status": "failed"})
		return
	}

	_ = db.UpdateSocialArtifact(artifact.ID, map[string]any{
		"caption": parsed.Caption,
		"status":  "completed",
	})
}

// enqueueVideo creates a shared video artifact (targeting tiktok + instagram)
// and renders it. Used by the campaign path; runs inside dispatchCampaign's
// goroutine so it can block.
func enqueueVideo(db *database.Service, userID, companyID int64, campaign models.Campaign, branding, stats, companyIDStr string) {
	platforms := []string{"tiktok", "instagram"}
	artifactID, err := createVideoArtifact(db, userID, companyID, campaign, platforms)
	if err != nil {
		log.Printf("[campaigns] failed to create video artifact: %v", err)
		return
	}
	renderVideo(db, userID, companyID, campaign, branding, stats, companyIDStr, artifactID, platforms)
}

// StartOneOffVideo creates a queued video artifact for a single platform and
// returns its id immediately, then renders it in the background. The caller
// (one-off endpoint) returns the id so the frontend poller can track it.
func StartOneOffVideo(db *database.Service, userID, companyID int64, campaign models.Campaign, platform string) (int64, error) {
	platforms := []string{platform}
	artifactID, err := createVideoArtifact(db, userID, companyID, campaign, platforms)
	if err != nil {
		return 0, err
	}
	go func() {
		companyIDStr := fmt.Sprintf("%d", companyID)
		branding, stats := gatherContext(db, companyIDStr, userID)
		renderVideo(db, userID, companyID, campaign, branding, stats, companyIDStr, artifactID, platforms)
	}()
	return artifactID, nil
}

// createVideoArtifact inserts a queued video artifact synchronously and returns
// its id. The heavy agent call + render job happen later in renderVideo.
func createVideoArtifact(db *database.Service, userID, companyID int64, campaign models.Campaign, platforms []string) (int64, error) {
	cid := campaign.ID
	primary := "tiktok"
	if len(platforms) > 0 {
		primary = platforms[0]
	}
	artifact := &models.SocialArtifact{
		UserID:     userID,
		CompanyID:  companyID,
		CampaignID: &cid,
		Platform:   primary,
		Type:       "video",
		Status:     "queued",
		Meta:       models.JSONB(mustJSON(map[string]any{"platforms": platforms})),
	}
	if err := db.CreateSocialArtifact(artifact); err != nil {
		return 0, err
	}
	return artifact.ID, nil
}

// renderVideo runs the video agent, builds the render spec, attaches it to the
// already-created artifact, and enqueues a render job. Marks the artifact failed
// on any error. Blocking — callers control whether it runs in a goroutine.
func renderVideo(db *database.Service, userID, companyID int64, campaign models.Campaign, branding, stats, companyIDStr string, artifactID int64, platforms []string) {
	mvpURL := resolveSuccessfulDeploymentLink(db, companyIDStr, userID, companyID)

	// Pull the latest published landing page so we can (a) tell the agent that
	// a fallback exists for mvp_mockup scenes, and (b) hand the worker the raw
	// HTML to render when the live URL screenshot fails.
	var publishedHTML string
	if lp, err := db.GetLatestPublishedLandingPage(companyIDStr, userID); err == nil {
		publishedHTML = lp.HTML
	}
	hasPublished := strings.TrimSpace(publishedHTML) != ""

	// Server picks the scene STRUCTURE deterministically (with randomness) so
	// the agent can't collapse to the same template every run. The agent only
	// fills copy for the slots we ask for.
	slots := pickSceneSlots(campaign.ID, mvpURL != "" || hasPublished)
	slotStrings := make([]string, len(slots))
	for i, s := range slots {
		slotStrings[i] = s.String()
	}
	log.Printf("[campaigns] calling video agent for campaign %d (mvp_url=%q, slots=%v)...", campaign.ID, mvpURL, slotStrings)

	raw, err := a2a.CallVideoAgent(companyIDStr, branding, stats, campaign.Brief, campaign.Voice, mvpURL, slotStrings, hasPublished)
	if err != nil {
		log.Printf("[campaigns] video agent failed: %v", err)
		_ = db.UpdateSocialArtifact(artifactID, map[string]any{"status": "failed"})
		return
	}
	log.Printf("[campaigns] video agent responded (%d chars)", len(raw))

	var concept video.AgentConcept
	if err := json.Unmarshal([]byte(stripFences(raw)), &concept); err != nil {
		log.Printf("[campaigns] video concept parse failed: %v (raw=%.200s)", err, raw)
		_ = db.UpdateSocialArtifact(artifactID, map[string]any{"status": "failed"})
		return
	}
	if len(concept.Scenes) == 0 {
		log.Printf("[campaigns] video concept has no scenes, marking failed")
		_ = db.UpdateSocialArtifact(artifactID, map[string]any{"status": "failed"})
		return
	}

	// Defense in depth: force the scene list to match the slots we requested.
	// If the agent drifted (wrong kind, missing variant, extra scenes), we
	// align it back to our plan so unexpected kinds never reach the renderer.
	concept.Scenes = alignScenesToSlots(concept.Scenes, slots)

	companyName := campaign.Name
	if company, err := db.GetCompanyByIDPublic(companyID); err == nil && company.Name != "" {
		companyName = company.Name
	}
	if doc, err := db.GetCompanyDoc(companyIDStr, userID); err == nil && doc.CompanyName != "" {
		companyName = doc.CompanyName
	}

	link := mvpURL

	spec := video.RenderSpec{
		Scenes: concept.Scenes,
		Outro: video.Outro{
			CompanyName: companyName,
			Catchphrase: concept.Catchphrase,
			Link:        link,
			BrandColor:  "#FF7828", // TODO: parse from companyDoc.BrandingDoc when stable
		},
		Music:        "", // worker selects from the music bucket
		Width:        1080,
		Height:       1920,
		SceneSeconds: 3.0,
		OutroSeconds: 3.5,
		Effects:      shuffleEffects(concept.Effects),
		Intro:        concept.Intro,
		Composition:  concept.Composition,
		MVPURL:       mvpURL,
		PublishedLandingHTML: publishedHTML,
	}
	specJSON, _ := json.Marshal(spec)

	// Attach the generated copy/scenes to the already-created artifact.
	_ = db.UpdateSocialArtifact(artifactID, map[string]any{
		"caption": concept.Caption,
		"meta":    models.JSONB(mustJSON(map[string]any{"platforms": platforms, "scenes": concept.Scenes, "catchphrase": concept.Catchphrase})),
	})

	job := &models.RenderJob{
		ID:         uuid.New().String(),
		ArtifactID: artifactID,
		CompanyID:  companyID,
		Status:     "queued",
		Spec:       models.JSONB(specJSON),
		MaxRetries: 3,
	}
	if err := db.CreateRenderJob(job); err != nil {
		log.Printf("[campaigns] failed to enqueue render job: %v", err)
		_ = db.UpdateSocialArtifact(artifactID, map[string]any{"status": "failed"})
		return
	}
	log.Printf("[campaigns] enqueued render job %s for artifact %d (company=%d)", job.ID, artifactID, companyID)
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// resolveSuccessfulDeploymentLink returns a public URL only when there's a real
// "successful deployment". Preference order:
//   1. Coolify deployment with status='running' → its FQDN
//   2. Latest published landing page → https://page.kampai.dev/p/<slug>
//   3. otherwise empty (no link drawn on the outro)
func resolveSuccessfulDeploymentLink(db *database.Service, companyIDStr string, userID, companyID int64) string {
	if company, err := db.GetCompanyByIDPublic(companyID); err == nil && company.Slug != "" {
		if dep, err := db.GetCompanyDeployment(company.Slug); err == nil && dep != nil && dep.Status == "running" && dep.FQDN != "" {
			return ensureScheme(dep.FQDN)
		}
	}
	if lp, err := db.GetLatestPublishedLandingPage(companyIDStr, userID); err == nil && lp.Slug != "" {
		return "https://page.kampai.dev/p/" + lp.Slug
	}
	return ""
}

func ensureScheme(host string) string {
	if strings.HasPrefix(host, "http://") || strings.HasPrefix(host, "https://") {
		return host
	}
	return "https://" + host
}

// gatherContext returns the branding doc and a compact real-data block for agents.
func gatherContext(db *database.Service, companyIDStr string, userID int64) (branding, stats string) {
	doc, err := db.GetCompanyDoc(companyIDStr, userID)
	if err == nil {
		branding = doc.BrandingDoc
	}

	var b strings.Builder
	if err == nil {
		if doc.CompanyName != "" {
			b.WriteString("Company: " + doc.CompanyName + "\n")
		}
		if doc.CompanyIdea != "" {
			b.WriteString("What we're building: " + doc.CompanyIdea + "\n")
		}
		if doc.BrandVibe != "" {
			b.WriteString("Brand vibe: " + doc.BrandVibe + "\n")
		}
	}
	if n, err := db.CountWaitingListByCompany(companyIDStr, userID); err == nil {
		b.WriteString(fmt.Sprintf("Waitlist signups: %d\n", n))
	}
	if lp, err := db.GetLatestPublishedLandingPage(companyIDStr, userID); err == nil && lp.Slug != "" {
		b.WriteString("Live landing page: https://page.kampai.dev/p/" + lp.Slug + "\n")
	}
	return branding, strings.TrimSpace(b.String())
}

// AutoGenerateCampaign creates a fully AI-driven campaign across all platforms
// and kicks off generation. Not wired to any route — intended for the CEO
// assistant to call later.
//
// TODO: wire to CEO assistant.
func AutoGenerateCampaign(db *database.Service, agentCfg *config.AgentsConfig, appCfg *config.AppConfig, userID, companyID int64) (*models.Campaign, error) {
	companyIDStr := fmt.Sprintf("%d", companyID)

	company, err := db.GetCompanyByIDPublic(companyID)
	if err != nil {
		return nil, fmt.Errorf("company not found: %w", err)
	}

	voice := "Confident, founder-led, building-in-public."
	brief := fmt.Sprintf("Drive awareness and waitlist signups for %s by highlighting real progress and the product's core value.", company.Name)

	platforms := []string{"x", "tiktok", "instagram", "linkedin"}
	campaign := &models.Campaign{
		UserID:    userID,
		CompanyID: companyID,
		Name:      "Auto Campaign for " + company.Name,
		Brief:     brief,
		Voice:     voice,
		Platforms: platformsJSON(platforms),
		Status:    "generating",
	}
	if err := db.CreateCampaign(campaign); err != nil {
		return nil, fmt.Errorf("create campaign: %w", err)
	}

	go dispatchCampaign(db, agentCfg, appCfg, userID, companyID, *campaign)
	_ = companyIDStr
	return campaign, nil
}
