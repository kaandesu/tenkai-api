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

func enqueueVideo(db *database.Service, userID, companyID int64, campaign models.Campaign, branding, stats, companyIDStr string) {
	cid := campaign.ID
	mvpURL := resolveSuccessfulDeploymentLink(db, companyIDStr, userID, companyID)
	log.Printf("[campaigns] calling video agent for campaign %d (mvp_url=%q)...", campaign.ID, mvpURL)
	raw, err := a2a.CallVideoAgent(companyIDStr, branding, stats, campaign.Brief, campaign.Voice, mvpURL)
	if err != nil {
		log.Printf("[campaigns] video agent failed: %v", err)
		return
	}
	log.Printf("[campaigns] video agent responded (%d chars)", len(raw))

	var concept video.AgentConcept
	if err := json.Unmarshal([]byte(stripFences(raw)), &concept); err != nil {
		log.Printf("[campaigns] video concept parse failed: %v (raw=%.200s)", err, raw)
		return
	}
	if len(concept.Scenes) == 0 {
		log.Printf("[campaigns] video concept has no scenes, skipping")
		return
	}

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
	}
	specJSON, _ := json.Marshal(spec)

	artifact := &models.SocialArtifact{
		UserID:     userID,
		CompanyID:  companyID,
		CampaignID: &cid,
		Platform:   "tiktok", // shared video; target platforms in meta
		Type:       "video",
		Caption:    concept.Caption,
		Status:     "queued",
		Meta:       models.JSONB(mustJSON(map[string]any{"platforms": []string{"tiktok", "instagram"}, "scenes": concept.Scenes, "catchphrase": concept.Catchphrase})),
	}
	if err := db.CreateSocialArtifact(artifact); err != nil {
		log.Printf("[campaigns] failed to create video artifact: %v", err)
		return
	}

	job := &models.RenderJob{
		ID:         uuid.New().String(),
		ArtifactID: artifact.ID,
		CompanyID:  companyID,
		Status:     "queued",
		Spec:       models.JSONB(specJSON),
		MaxRetries: 3,
	}
	if err := db.CreateRenderJob(job); err != nil {
		log.Printf("[campaigns] failed to enqueue render job: %v", err)
		_ = db.UpdateSocialArtifact(artifact.ID, map[string]any{"status": "failed"})
		return
	}
	log.Printf("[campaigns] enqueued render job %s for artifact %d (company=%d)", job.ID, artifact.ID, companyID)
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
