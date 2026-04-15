package twitter

import (
	"encoding/json"
	"fmt"
	"founders-toolkit-api/internal/a2a"
	"founders-toolkit-api/internal/actions"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/models"
	twitterpkg "founders-toolkit-api/pkg/twitter"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// companyStats holds real data about a company gathered before tweet generation.
type companyStats struct {
	FounderName        string
	FounderAbout       string
	CompanyName        string
	CompanyIdea        string
	BrandVibe          string
	WaitlistCount      int64
	SocialPostsCount   int64
	LandingPagesCount  int64
	PublishedPageURL   string // empty if no published page
	ActiveAgents       []string
}

// gatherCompanyStats pulls real metrics from the DB for the given company.
// All queries are best-effort — failures are logged but don't abort generation.
func gatherCompanyStats(db *database.Service, companyIDStr string, userID int64, company models.Company, companyDoc *models.CompanyDoc) companyStats {
	stats := companyStats{
		CompanyName: company.Name,
	}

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
		stats.PublishedPageURL = "https://api.agentcompany.cloud/p/" + lp.Slug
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

// formatStatsForAgent converts gathered stats into a readable block for the AI agent.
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
	if len(s.ActiveAgents) > 0 {
		b.WriteString(fmt.Sprintf("Active AI agents building the product: %s\n", strings.Join(s.ActiveAgents, ", ")))
	}

	return strings.TrimSpace(b.String())
}

type tweetJSON struct {
	Tweet       string `json:"tweet"`
	SearchQuery string `json:"search_query"`
}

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

// runTwitterPipeline does all the AI generation + posting work for an already-created post record.
// It is blocking — callers must invoke it in a goroutine.
func runTwitterPipeline(db *database.Service, agentCfg *config.AgentsConfig, userID, companyID, postID int64) {
	companyIDStr := fmt.Sprintf("%d", companyID)

	fail := func(msg string, err error) {
		log.Printf("[twitter] id=%d error: %s: %v", postID, msg, err)
		if dbErr := db.FinalizeSocialMediaPost(postID, "", "", "", "", "", "failed"); dbErr != nil {
			log.Printf("[twitter] id=%d failed to mark as failed: %v", postID, dbErr)
		}
	}

	company, err := db.GetCompanyByIDPublic(companyID)
	if err != nil {
		fail("company not found", err)
		return
	}

	// Day number = how many twitter posts exist for this company (including the current one)
	existingCount, countErr := db.CountTwitterPostsByCompany(companyIDStr, userID)
	if countErr != nil {
		existingCount = 1
	}
	dayNumber := fmt.Sprintf("%d", existingCount)

	var brandingDoc, companyContext string
	var docPtr *models.CompanyDoc
	companyDoc, docErr := db.GetCompanyDoc(companyIDStr, userID)
	if docErr == nil {
		brandingDoc = companyDoc.BrandingDoc
		companyContext = companyDoc.About + "\n" + companyDoc.CompanyIdea
		docPtr = &companyDoc
		log.Printf("[twitter] id=%d company doc loaded (branding=%d chars, context=%d chars)", postID, len(brandingDoc), len(companyContext))
	} else {
		companyContext = company.Description
		log.Printf("[twitter] id=%d no company doc found, using company description", postID)
	}

	stats := gatherCompanyStats(db, companyIDStr, userID, company, docPtr)
	statsBlock := formatStatsForAgent(stats)
	log.Printf("[twitter] id=%d gathered company stats (%d chars)", postID, len(statsBlock))

	var plan string
	cachedPlan, planErr := db.GetAgentPlan(companyIDStr, userID, "twitter")
	if planErr == nil {
		log.Printf("[twitter] id=%d using cached twitter plan (%d chars)", postID, len(cachedPlan.Plan))
		plan = cachedPlan.Plan
	} else {
		log.Printf("[twitter] id=%d calling orchestrator to build twitter plan...", postID)
		var orchErr error
		plan, orchErr = a2a.CallOrchestrator("social_media", companyContext, brandingDoc)
		if orchErr != nil {
			fail("orchestrator failed", orchErr)
			return
		}
		log.Printf("[twitter] id=%d twitter plan ready (%d chars), caching...", postID, len(plan))
		agentPlan := &models.AgentPlan{
			UserID:    userID,
			CompanyID: companyID,
			Type:      "twitter",
			Plan:      plan,
		}
		if err := db.CreateAgentPlan(agentPlan); err != nil {
			log.Printf("[twitter] id=%d warning: failed to cache plan: %v", postID, err)
		} else {
			log.Printf("[twitter] id=%d plan created and cached (id=%d)", postID, agentPlan.ID)
		}
	}

	planID := uuid.New().String()
	log.Printf("[twitter] id=%d calling twitter agent (plan_id=%s, day=%s)...", postID, planID, dayNumber)
	rawJSON, agentErr := a2a.CallTwitterAgent(planID, plan, brandingDoc, statsBlock, companyIDStr, "twitter", dayNumber)
	if agentErr != nil {
		fail("twitter agent failed", agentErr)
		return
	}
	log.Printf("[twitter] id=%d twitter agent response (%d chars): %.200s", postID, len(rawJSON), rawJSON)

	rawJSON = strings.TrimSpace(rawJSON)
	if strings.HasPrefix(rawJSON, "```") {
		nl := strings.IndexByte(rawJSON, '\n')
		if nl != -1 {
			rawJSON = rawJSON[nl+1:]
		}
		if idx := strings.LastIndex(rawJSON, "```"); idx != -1 {
			rawJSON = rawJSON[:idx]
		}
		rawJSON = strings.TrimSpace(rawJSON)
	}

	var parsed tweetJSON
	if err := json.Unmarshal([]byte(rawJSON), &parsed); err != nil {
		fail(fmt.Sprintf("failed to parse agent JSON response: %s", rawJSON), err)
		return
	}
	log.Printf("[twitter] id=%d parsed tweet (%d chars), search_query=%q", postID, len(parsed.Tweet), parsed.SearchQuery)

	// Enforce Twitter's 280-character limit
	tweetText := parsed.Tweet
	if len([]rune(tweetText)) > 280 {
		runes := []rune(tweetText)
		tweetText = string(runes[:277]) + "..."
		log.Printf("[twitter] id=%d tweet truncated to 280 chars", postID)
	}

	searchQuery := parsed.SearchQuery
	if searchQuery == "" {
		searchQuery = "startup building coding"
	}
	log.Printf("[twitter] id=%d searching Pexels for %q", postID, searchQuery)

	imageURL, pexErr := pexelsSearch(searchQuery)
	if pexErr != nil {
		log.Printf("[twitter] id=%d pexels search failed (non-fatal): %v", postID, pexErr)
		imageURL = ""
	} else {
		log.Printf("[twitter] id=%d Pexels image URL: %.100s", postID, imageURL)
	}

	log.Printf("[twitter] id=%d posting tweet to X...", postID)
	tweetID, postErr := twitterpkg.PostTweet(tweetText)
	if postErr != nil {
		fail("failed to post tweet to X", postErr)
		return
	}
	log.Printf("[twitter] id=%d tweet posted to X (tweet_id=%s)", postID, tweetID)

	title := tweetText
	if len([]rune(title)) > 60 {
		title = string([]rune(title)[:57]) + "..."
	}

	if dbErr := db.FinalizeSocialMediaPost(postID, title, tweetText, "", imageURL, "", "completed"); dbErr != nil {
		fail("failed to finalize post", dbErr)
		return
	}

	postedAt := time.Now()
	if dbErr := db.SetTweetID(postID, tweetID, postedAt); dbErr != nil {
		log.Printf("[twitter] id=%d warning: failed to save tweet_id: %v", postID, dbErr)
	}

	log.Printf("[twitter] id=%d completed (tweet_id=%s)", postID, tweetID)
	actions.RecordAgentAction(db, agentCfg, companyID, "Twitter Agent")
}

// RunTwitterPostGeneration creates a new post record and runs the pipeline.
// Used by the scheduler. Callers should invoke it in a goroutine.
func RunTwitterPostGeneration(db *database.Service, agentCfg *config.AgentsConfig, appCfg *config.AppConfig, userID int64, companyID int64) {
	post := &models.SocialMediaPost{
		UserID:    userID,
		CompanyID: companyID,
		Platform:  "twitter",
		Status:    "ongoing",
	}
	if err := db.CreateSocialMediaPost(post); err != nil {
		log.Printf("[twitter] db error creating entry for scheduler run: %v", err)
		return
	}
	log.Printf("[twitter] scheduler created entry id=%d for company=%d", post.ID, companyID)
	runTwitterPipeline(db, agentCfg, userID, companyID, post.ID)
}

func GenerateTwitterPost(db *database.Service, agentCfg *config.AgentsConfig, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")
		company, err := db.GetCompanyByID(companyID, user.ID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "company not found"})
			return
		}

		post := &models.SocialMediaPost{
			UserID:    user.ID,
			CompanyID: company.ID,
			Platform:  "twitter",
			Status:    "ongoing",
		}
		if err := db.CreateSocialMediaPost(post); err != nil {
			log.Printf("[twitter] db error creating entry: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create twitter post entry"})
			return
		}

		log.Printf("[twitter] created entry id=%d for company=%s, starting background generation", post.ID, companyID)
		c.JSON(http.StatusAccepted, gin.H{"id": post.ID, "status": "ongoing"})

		go runTwitterPipeline(db, agentCfg, user.ID, company.ID, post.ID)
	}
}

func ListTwitterPosts(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")
		if _, err := db.GetCompanyByID(companyID, user.ID); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "company not found"})
			return
		}

		posts, err := db.GetTwitterPostsByCompany(companyID, user.ID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch twitter posts"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"count": len(posts), "posts": posts})
	}
}

func GetTwitterPost(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")
		postID := c.Param("postId")

		post, err := db.GetTwitterPostByID(postID, companyID, user.ID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "twitter post not found"})
			return
		}

		c.JSON(http.StatusOK, post)
	}
}
