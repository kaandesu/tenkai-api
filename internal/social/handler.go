package social

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"founders-toolkit-api/internal/a2a"
	"founders-toolkit-api/internal/actions"
	"founders-toolkit-api/internal/campaigns"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/models"
	twitterpkg "founders-toolkit-api/pkg/twitter"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/openai/openai-go/v2"
	"github.com/openai/openai-go/v2/packages/param"
)

// --- JSON shapes returned by the social agent ---

type linkedinPostJSON struct {
	Title       string `json:"title"`
	Caption     string `json:"caption"`
	ImagePrompt string `json:"image_prompt"`
	SearchQuery string `json:"search_query"`
}

type twitterPostJSON struct {
	Tweet       string `json:"tweet"`
	SearchQuery string `json:"search_query"`
}

// --- Pexels ---

type pexelsResponse struct {
	Photos []struct {
		Src struct {
			Large string `json:"large"`
		} `json:"src"`
	} `json:"photos"`
}

func pexelsSearch(query string) (string, error) {
	apiKey := os.Getenv("PEXELS_API_KEY")
	if apiKey == "" {
		return "", fmt.Errorf("PEXELS_API_KEY not set")
	}
	endpoint := "https://api.pexels.com/v1/search?per_page=1&orientation=landscape&query=" + url.QueryEscape(query)
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("build pexels request: %w", err)
	}
	req.Header.Set("Authorization", apiKey)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("pexels request failed: %w", err)
	}
	defer resp.Body.Close()
	var result pexelsResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("decode pexels response: %w", err)
	}
	if len(result.Photos) == 0 {
		return "", fmt.Errorf("pexels returned no photos for query %q", query)
	}
	return result.Photos[0].Src.Large, nil
}

// --- Company stats (used for Twitter posts) ---

type companyStats struct {
	FounderName       string
	FounderAbout      string
	CompanyName       string
	CompanyIdea       string
	BrandVibe         string
	WaitlistCount     int64
	SocialPostsCount  int64
	LandingPagesCount int64
	PublishedPageURL  string
	DeployedAppURL    string
	ActiveAgents      []string
}

func gatherCompanyStats(db *database.Service, companyIDStr string, userID int64, company models.Company, companyDoc *models.CompanyDoc) companyStats {
	stats := companyStats{CompanyName: company.Name}
	if companyDoc != nil {
		stats.FounderName = companyDoc.UserName
		stats.FounderAbout = companyDoc.About
		stats.CompanyName = companyDoc.CompanyName
		stats.CompanyIdea = companyDoc.CompanyIdea
		stats.BrandVibe = companyDoc.BrandVibe
	}
	if n, err := db.CountWaitingListByCompany(companyIDStr, userID); err == nil {
		stats.WaitlistCount = n
	}
	if n, err := db.CountSocialMediaPostsByCompany(companyIDStr, userID); err == nil {
		stats.SocialPostsCount = n
	}
	if n, err := db.CountLandingPagesByCompany(companyIDStr, userID); err == nil {
		stats.LandingPagesCount = n
	}
	if lp, err := db.GetLatestPublishedLandingPage(companyIDStr, userID); err == nil && lp.Slug != "" {
		stats.PublishedPageURL = "https://page.kampai.dev/p/" + lp.Slug
	}
	if deployment, err := db.GetCompanyDeployment(company.Slug); err == nil && deployment.Status == "running" {
		stats.DeployedAppURL = deployment.FQDN
	}
	if agents, err := db.GetCompanyAgentsByCompanyID(companyIDStr, userID); err == nil {
		for _, ag := range agents {
			if ag.Status == "active" || ag.Status == "sleeping" {
				stats.ActiveAgents = append(stats.ActiveAgents, ag.Name)
			}
		}
	}
	return stats
}

func formatStatsForAgent(s companyStats) string {
	var b strings.Builder
	if s.FounderName != "" {
		b.WriteString(fmt.Sprintf("Founder: %s\n", s.FounderName))
	}
	if s.FounderAbout != "" {
		b.WriteString(fmt.Sprintf("About the founder: %s\n", s.FounderAbout))
	}
	if s.CompanyName != "" {
		b.WriteString(fmt.Sprintf("Company: %s\n", s.CompanyName))
	}
	if s.CompanyIdea != "" {
		b.WriteString(fmt.Sprintf("What we're building: %s\n", s.CompanyIdea))
	}
	if s.BrandVibe != "" {
		b.WriteString(fmt.Sprintf("Brand vibe: %s\n", s.BrandVibe))
	}
	b.WriteString(fmt.Sprintf("Waitlist signups so far: %d\n", s.WaitlistCount))
	b.WriteString(fmt.Sprintf("AI-generated social posts created: %d\n", s.SocialPostsCount))
	b.WriteString(fmt.Sprintf("Landing pages built by AI: %d\n", s.LandingPagesCount))
	if s.PublishedPageURL != "" {
		b.WriteString(fmt.Sprintf("Live landing page: %s\n", s.PublishedPageURL))
	}
	if s.DeployedAppURL != "" {
		b.WriteString(fmt.Sprintf("Live MVP (deployed app): %s\n", s.DeployedAppURL))
	}
	if len(s.ActiveAgents) > 0 {
		b.WriteString(fmt.Sprintf("Active AI agents building the product: %s\n", strings.Join(s.ActiveAgents, ", ")))
	}
	return strings.TrimSpace(b.String())
}

// --- Twitter character counting ---

// twitterWeightedLen returns the weighted character count Twitter uses.
// All URLs (http:// or https://) count as exactly 23 chars regardless of actual length.
func twitterWeightedLen(text string) int {
	// Replace each URL with a 23-char placeholder before counting
	result := strings.Builder{}
	remaining := text
	placeholder := strings.Repeat("x", 23)
	for {
		hi := strings.Index(remaining, "https://")
		hi2 := strings.Index(remaining, "http://")
		start := -1
		if hi != -1 && (hi2 == -1 || hi <= hi2) {
			start = hi
		} else if hi2 != -1 {
			start = hi2
		}
		if start == -1 {
			result.WriteString(remaining)
			break
		}
		result.WriteString(remaining[:start])
		result.WriteString(placeholder)
		rest := remaining[start:]
		// advance past the URL (everything up to the next space or end)
		if spaceIdx := strings.IndexByte(rest, ' '); spaceIdx != -1 {
			remaining = rest[spaceIdx:]
		} else {
			break
		}
	}
	return len([]rune(result.String()))
}

// trimToTwitterLimit trims text to fit Twitter's 280 weighted char limit,
// cutting at the last word boundary. Never adds ellipsis.
func trimToTwitterLimit(text string) string {
	if twitterWeightedLen(text) <= 280 {
		return text
	}
	words := strings.Fields(text)
	for len(words) > 1 {
		words = words[:len(words)-1]
		candidate := strings.Join(words, " ")
		if twitterWeightedLen(candidate) <= 280 {
			return candidate
		}
	}
	return strings.Join(words, " ")
}

// --- Shared helpers ---

func stripMarkdownFences(raw string) string {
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

// --- LinkedIn pipeline ---

func runLinkedinPipeline(db *database.Service, agentCfg *config.AgentsConfig, userID, companyID, postID int64) {
	tag := fmt.Sprintf("[social/linkedin] id=%d", postID)
	companyIDStr := fmt.Sprintf("%d", companyID)

	fail := func(msg string, err error) {
		log.Printf("%s error: %s: %v", tag, msg, err)
		_ = db.FinalizeSocialMediaPost(postID, "", "", "", "", "", "failed")
	}

	company, err := db.GetCompanyByIDPublic(companyID)
	if err != nil {
		fail("company not found", err)
		return
	}

	var brandingDoc, companyContext string
	var docPtr *models.CompanyDoc
	companyDoc, docErr := db.GetCompanyDoc(companyIDStr, userID)
	if docErr == nil {
		brandingDoc = companyDoc.BrandingDoc
		companyContext = companyDoc.About + "\n" + companyDoc.CompanyIdea
		docPtr = &companyDoc
		log.Printf("%s company doc loaded (branding=%d chars)", tag, len(brandingDoc))
	} else {
		companyContext = company.Description
		log.Printf("%s no company doc, using description", tag)
	}

	stats := gatherCompanyStats(db, companyIDStr, userID, company, docPtr)
	statsBlock := formatStatsForAgent(stats)
	log.Printf("%s gathered company stats (%d chars)", tag, len(statsBlock))

	var plan string
	cached, planErr := db.GetAgentPlan(companyIDStr, userID, "social_media")
	if planErr == nil {
		plan = cached.Plan
		log.Printf("%s using cached plan (%d chars)", tag, len(plan))
	} else {
		plan, err = a2a.CallOrchestrator("social_media", companyContext, brandingDoc)
		if err != nil {
			fail("orchestrator failed", err)
			return
		}
		log.Printf("%s plan ready (%d chars), caching", tag, len(plan))
		_ = db.CreateAgentPlan(&models.AgentPlan{UserID: userID, CompanyID: companyID, Type: "social_media", Plan: plan})
	}

	planID := uuid.New().String()
	rawJSON, err := a2a.CallSocialAgent(planID, plan, brandingDoc, statsBlock, companyIDStr, "linkedin", "")
	if err != nil {
		fail("social agent failed", err)
		return
	}
	log.Printf("%s agent response (%d chars): %.200s", tag, len(rawJSON), rawJSON)

	rawJSON = stripMarkdownFences(rawJSON)
	var parsed linkedinPostJSON
	if err := json.Unmarshal([]byte(rawJSON), &parsed); err != nil {
		fail(fmt.Sprintf("failed to parse agent JSON: %s", rawJSON), err)
		return
	}

	searchQuery := parsed.SearchQuery
	if searchQuery == "" {
		searchQuery = parsed.Title
	}
	imageURL, pexErr := pexelsSearch(searchQuery)
	if pexErr != nil {
		fail("pexels search failed", pexErr)
		return
	}
	log.Printf("%s Pexels image: %.100s", tag, imageURL)

	if err := db.FinalizeSocialMediaPost(postID, parsed.Title, parsed.Caption, parsed.ImagePrompt, imageURL, "", "completed"); err != nil {
		fail("failed to finalize post", err)
		return
	}
	log.Printf("%s completed", tag)
	actions.RecordAgentAction(db, agentCfg, companyID, "Social Media Agent")
}

// --- Twitter pipeline ---

func runTwitterPipeline(db *database.Service, agentCfg *config.AgentsConfig, userID, companyID, postID int64) {
	tag := fmt.Sprintf("[social/twitter] id=%d", postID)
	companyIDStr := fmt.Sprintf("%d", companyID)

	fail := func(msg string, err error) {
		log.Printf("%s error: %s: %v", tag, msg, err)
		_ = db.FinalizeSocialMediaPost(postID, "", "", "", "", "", "failed")
	}

	company, err := db.GetCompanyByIDPublic(companyID)
	if err != nil {
		fail("company not found", err)
		return
	}

	var brandingDoc, companyContext string
	var docPtr *models.CompanyDoc
	companyDoc, docErr := db.GetCompanyDoc(companyIDStr, userID)
	if docErr == nil {
		brandingDoc = companyDoc.BrandingDoc
		companyContext = companyDoc.About + "\n" + companyDoc.CompanyIdea
		docPtr = &companyDoc
		log.Printf("%s company doc loaded (branding=%d chars)", tag, len(brandingDoc))
	} else {
		companyContext = company.Description
		log.Printf("%s no company doc, using description", tag)
	}

	stats := gatherCompanyStats(db, companyIDStr, userID, company, docPtr)
	statsBlock := formatStatsForAgent(stats)
	log.Printf("%s gathered company stats (%d chars)", tag, len(statsBlock))

	var plan string
	cached, planErr := db.GetAgentPlan(companyIDStr, userID, "twitter")
	if planErr == nil {
		plan = cached.Plan
		log.Printf("%s using cached twitter plan (%d chars)", tag, len(plan))
	} else {
		plan, err = a2a.CallOrchestrator("social_media", companyContext, brandingDoc)
		if err != nil {
			fail("orchestrator failed", err)
			return
		}
		log.Printf("%s plan ready (%d chars), caching", tag, len(plan))
		_ = db.CreateAgentPlan(&models.AgentPlan{UserID: userID, CompanyID: companyID, Type: "twitter", Plan: plan})
	}

	planID := uuid.New().String()
	log.Printf("%s calling social agent...", tag)
	rawJSON, err := a2a.CallSocialAgent(planID, plan, brandingDoc, statsBlock, companyIDStr, "twitter", "")
	if err != nil {
		fail("social agent failed", err)
		return
	}
	log.Printf("%s agent response (%d chars): %.200s", tag, len(rawJSON), rawJSON)

	rawJSON = stripMarkdownFences(rawJSON)
	var parsed twitterPostJSON
	if err := json.Unmarshal([]byte(rawJSON), &parsed); err != nil {
		fail(fmt.Sprintf("failed to parse agent JSON: %s", rawJSON), err)
		return
	}

	tweetText := trimToTwitterLimit(parsed.Tweet)
	if tweetText != parsed.Tweet {
		log.Printf("%s tweet trimmed to fit 280 weighted chars (raw=%d)", tag, len([]rune(tweetText)))
	}
	log.Printf("%s parsed tweet (raw=%d chars, weighted=%d)", tag, len([]rune(tweetText)), twitterWeightedLen(tweetText))

	log.Printf("%s posting tweet to X...", tag)
	tweetID, postErr := twitterpkg.PostTweet(tweetText)
	if postErr != nil {
		fail("failed to post tweet to X", postErr)
		return
	}
	log.Printf("%s tweet posted (tweet_id=%s)", tag, tweetID)

	title := tweetText
	if len([]rune(title)) > 60 {
		title = string([]rune(title)[:57]) + "..."
	}

	if err := db.FinalizeSocialMediaPost(postID, title, tweetText, "", "", "", "completed"); err != nil {
		fail("failed to finalize post", err)
		return
	}

	postedAt := time.Now()
	if err := db.SetTweetID(postID, tweetID, postedAt); err != nil {
		log.Printf("%s warning: failed to save tweet_id: %v", tag, err)
	}

	log.Printf("%s completed (tweet_id=%s)", tag, tweetID)
	actions.RecordAgentAction(db, agentCfg, companyID, "Social Media Agent")
}

// --- Public entry points ---

// RunSocialPostGeneration creates a new post record and runs the appropriate pipeline.
// Used by the scheduler. Callers should invoke it in a goroutine.
func RunSocialPostGeneration(db *database.Service, agentCfg *config.AgentsConfig, appCfg *config.AppConfig, userID int64, companyID int64, platform string) {
	if platform == "" {
		platform = appCfg.Social.DefaultPlatform
	}
	post := &models.SocialMediaPost{
		UserID:    userID,
		CompanyID: companyID,
		Platform:  platform,
		Status:    "ongoing",
	}
	if err := db.CreateSocialMediaPost(post); err != nil {
		log.Printf("[social] db error creating entry for scheduler run (platform=%s): %v", platform, err)
		return
	}
	log.Printf("[social] scheduler created entry id=%d for company=%d platform=%s", post.ID, companyID, platform)

	switch platform {
	case "twitter":
		runTwitterPipeline(db, agentCfg, userID, companyID, post.ID)
	default:
		runLinkedinPipeline(db, agentCfg, userID, companyID, post.ID)
	}
}

// GenerateSocialMediaPost handles POST /companies/:id/social-media/:media/generate.
func GenerateSocialMediaPost(db *database.Service, agentCfg *config.AgentsConfig, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")
		platform := c.Param("media")
		if platform == "" {
			platform = appCfg.Social.DefaultPlatform
		}

		company, err := db.GetCompanyByID(companyID, user.ID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "company not found"})
			return
		}

		// Video platforms (tiktok/instagram) generate a real rendered video
		// artifact via the campaign pipeline, grouped under the company's
		// invisible one-off campaign. This is what the artifact poller expects —
		// previously these fell through to the text pipeline and never produced
		// an artifact, so the optimistic placeholder vanished.
		switch platform {
		case "tiktok", "instagram":
			campaign, err := db.GetOrCreateOneOffCampaign(company.ID, user.ID, platform, oneOffVoice)
			if err != nil {
				log.Printf("[social] failed to resolve one-off campaign: %v", err)
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to start generation"})
				return
			}
			artifactID, err := campaigns.StartOneOffVideo(db, user.ID, company.ID, campaign, platform)
			if err != nil {
				log.Printf("[social] failed to start one-off video: %v", err)
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to start generation"})
				return
			}
			log.Printf("[social] one-off video artifact id=%d company=%s platform=%s queued", artifactID, companyID, platform)
			c.JSON(http.StatusAccepted, gin.H{"id": artifactID, "status": "queued", "platform": platform})
			return
		}

		post := &models.SocialMediaPost{
			UserID:    user.ID,
			CompanyID: company.ID,
			Platform:  platform,
			Status:    "ongoing",
		}
		if err := db.CreateSocialMediaPost(post); err != nil {
			log.Printf("[social] db error creating entry: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create post entry"})
			return
		}

		log.Printf("[social] created entry id=%d company=%s platform=%s, starting generation", post.ID, companyID, platform)
		c.JSON(http.StatusAccepted, gin.H{"id": post.ID, "status": "ongoing", "platform": platform})

		switch platform {
		case "twitter":
			go runTwitterPipeline(db, agentCfg, user.ID, company.ID, post.ID)
		default:
			go runLinkedinPipeline(db, agentCfg, user.ID, company.ID, post.ID)
		}
	}
}

// oneOffVoice is the neutral default voice for the invisible one-off campaign —
// deliberately not the building-in-public campaign default.
const oneOffVoice = "Clear, authentic founder voice."

// ListPlatformPosts handles GET /companies/:id/social-media/:media.
func ListPlatformPosts(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")
		platform := c.Param("media")

		if _, err := db.GetCompanyByID(companyID, user.ID); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "company not found"})
			return
		}

		posts, err := db.GetSocialMediaPostsByPlatform(companyID, user.ID, platform)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch posts"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"count": len(posts), "posts": posts})
	}
}

// GetPlatformPost handles GET /companies/:id/social-media/:media/:postId.
func GetPlatformPost(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")
		postID := c.Param("postId")

		post, err := db.GetSocialMediaPostByID(postID, companyID, user.ID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "post not found"})
			return
		}

		c.JSON(http.StatusOK, post)
	}
}

// GenerateSocialPost is kept for backward compatibility with the scheduler's DALL-E path.
// Deprecated: use GenerateSocialMediaPost.
func GenerateSocialPost(db *database.Service, agentCfg *config.AgentsConfig, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")
		company, err := db.GetCompanyByID(companyID, user.ID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "company not found"})
			return
		}

		var body struct {
			Platform string `json:"platform"`
		}
		_ = c.ShouldBindJSON(&body)
		if body.Platform == "" {
			body.Platform = appCfg.Social.DefaultPlatform
		}

		c.JSON(http.StatusAccepted, gin.H{"status": "ongoing"})
		go runDALLELinkedinPipeline(db, agentCfg, appCfg, user.ID, company.ID, body.Platform)
	}
}

// runDALLELinkedinPipeline is the legacy DALL-E image generation path (kept for /generate endpoint).
func runDALLELinkedinPipeline(db *database.Service, agentCfg *config.AgentsConfig, appCfg *config.AppConfig, userID, companyID int64, platform string) {
	companyIDStr := fmt.Sprintf("%d", companyID)

	if platform == "" {
		platform = appCfg.Social.DefaultPlatform
	}

	company, err := db.GetCompanyByIDPublic(companyID)
	if err != nil {
		log.Printf("[social/dalle] company %d not found: %v", companyID, err)
		return
	}

	post := &models.SocialMediaPost{
		UserID:    userID,
		CompanyID: companyID,
		Platform:  platform,
		Status:    "ongoing",
	}
	if err := db.CreateSocialMediaPost(post); err != nil {
		log.Printf("[social/dalle] db error creating entry: %v", err)
		return
	}
	postID := post.ID

	fail := func(msg string, err error) {
		log.Printf("[social/dalle] id=%d error: %s: %v", postID, msg, err)
		_ = db.FinalizeSocialMediaPost(postID, "", "", "", "", "", "failed")
	}

	var brandingDoc, companyContext string
	companyDoc, docErr := db.GetCompanyDoc(companyIDStr, userID)
	if docErr == nil {
		brandingDoc = companyDoc.BrandingDoc
		companyContext = companyDoc.About + "\n" + companyDoc.CompanyIdea
	} else {
		companyContext = company.Description
	}

	var plan string
	cached, planErr := db.GetAgentPlan(companyIDStr, userID, "social_media")
	if planErr == nil {
		plan = cached.Plan
	} else {
		plan, err = a2a.CallOrchestrator("social_media", companyContext, brandingDoc)
		if err != nil {
			fail("orchestrator failed", err)
			return
		}
		_ = db.CreateAgentPlan(&models.AgentPlan{UserID: userID, CompanyID: companyID, Type: "social_media", Plan: plan})
	}

	planID := uuid.New().String()
	rawJSON, err := a2a.CallSocialAgent(planID, plan, brandingDoc, "", companyIDStr, platform, "")
	if err != nil {
		fail("social agent failed", err)
		return
	}

	rawJSON = stripMarkdownFences(rawJSON)
	var parsed linkedinPostJSON
	if err := json.Unmarshal([]byte(rawJSON), &parsed); err != nil {
		fail(fmt.Sprintf("failed to parse agent JSON: %s", rawJSON), err)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	client := openai.NewClient()
	imgResp, imgErr := client.Images.Generate(ctx, openai.ImageGenerateParams{
		Prompt:         parsed.ImagePrompt,
		Model:          openai.ImageModelDallE2,
		N:              param.NewOpt[int64](1),
		Size:           openai.ImageGenerateParamsSize256x256,
		ResponseFormat: openai.ImageGenerateParamsResponseFormatURL,
	})
	if imgErr != nil || len(imgResp.Data) == 0 {
		fail("DALL-E image generation failed", imgErr)
		return
	}
	imageURL := imgResp.Data[0].URL

	fetchCtx, fetchCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer fetchCancel()
	req, _ := http.NewRequestWithContext(fetchCtx, http.MethodGet, imageURL, nil)
	httpResp, fetchErr := http.DefaultClient.Do(req)
	if fetchErr != nil {
		fail("failed to fetch image bytes", fetchErr)
		return
	}
	defer httpResp.Body.Close()
	imgBytes, _ := io.ReadAll(httpResp.Body)
	imageBase64 := base64.StdEncoding.EncodeToString(imgBytes)

	if err := db.FinalizeSocialMediaPost(postID, parsed.Title, parsed.Caption, parsed.ImagePrompt, imageURL, imageBase64, "completed"); err != nil {
		fail("failed to finalize post", err)
		return
	}
	actions.RecordAgentAction(db, agentCfg, companyID, "Social Media Agent")
}
