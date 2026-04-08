package social

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"founders-toolkit-api/internal/a2a"
	"founders-toolkit-api/internal/actions"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/models"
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

type socialPostJSON struct {
	Title       string `json:"title"`
	Caption     string `json:"caption"`
	ImagePrompt string `json:"image_prompt"`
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

// RunSocialPostGeneration runs the full social post generation pipeline (DALL-E variant).
// It creates the SocialMediaPost record, calls orchestrator + social agent + DALL-E, and finalizes.
// This function is blocking — callers should invoke it in a goroutine.
func RunSocialPostGeneration(db *database.Service, agentCfg *config.AgentsConfig, appCfg *config.AppConfig, userID int64, companyID int64, platform string) {
	companyIDStr := fmt.Sprintf("%d", companyID)

	if platform == "" {
		platform = appCfg.Social.DefaultPlatform
	}

	company, err := db.GetCompanyByIDPublic(companyID)
	if err != nil {
		log.Printf("[social] company %d not found: %v", companyID, err)
		return
	}

	post := &models.SocialMediaPost{
		UserID:    userID,
		CompanyID: companyID,
		Platform:  platform,
		Status:    "ongoing",
	}
	if err := db.CreateSocialMediaPost(post); err != nil {
		log.Printf("[social] db error creating entry: %v", err)
		return
	}
	postID := post.ID
	log.Printf("[social] created entry id=%d for company=%d, starting generation", postID, companyID)

	fail := func(msg string, err error) {
		log.Printf("[social] id=%d error: %s: %v", postID, msg, err)
		if dbErr := db.FinalizeSocialMediaPost(postID, "", "", "", "", "", "failed"); dbErr != nil {
			log.Printf("[social] id=%d failed to mark as failed: %v", postID, dbErr)
		}
	}

	var brandingDoc, companyContext string
	companyDoc, docErr := db.GetCompanyDoc(companyIDStr, userID)
	if docErr == nil {
		brandingDoc = companyDoc.BrandingDoc
		companyContext = companyDoc.About + "\n" + companyDoc.CompanyIdea
		log.Printf("[social] id=%d company doc loaded (branding=%d chars, context=%d chars)", postID, len(brandingDoc), len(companyContext))
	} else {
		companyContext = company.Description
		log.Printf("[social] id=%d no company doc found, using company description", postID)
	}

	var plan string
	cachedPlan, planErr := db.GetAgentPlan(companyIDStr, userID, "social_media")
	if planErr == nil {
		log.Printf("[social] id=%d using cached social_media plan (%d chars)", postID, len(cachedPlan.Plan))
		plan = cachedPlan.Plan
	} else {
		log.Printf("[social] id=%d calling orchestrator to build social media plan...", postID)
		var orchErr error
		plan, orchErr = a2a.CallOrchestrator("social_media", companyContext, brandingDoc)
		if orchErr != nil {
			fail("orchestrator failed", orchErr)
			return
		}
		log.Printf("[social] id=%d social media plan ready (%d chars), caching...", postID, len(plan))
		agentPlan := &models.AgentPlan{
			UserID:    userID,
			CompanyID: companyID,
			Type:      "social_media",
			Plan:      plan,
		}
		if err := db.CreateAgentPlan(agentPlan); err != nil {
			log.Printf("[social] id=%d warning: failed to cache plan: %v", postID, err)
		} else {
			log.Printf("[social] id=%d plan created and cached (id=%d)", postID, agentPlan.ID)
		}
	}

	planID := uuid.New().String()
	log.Printf("[social] id=%d calling social agent (plan_id=%s)...", postID, planID)
	rawJSON, agentErr := a2a.CallSocialAgent(planID, plan, brandingDoc, companyIDStr, platform)
	if agentErr != nil {
		fail("social agent failed", agentErr)
		return
	}
	log.Printf("[social] id=%d social agent response (%d chars): %.200s", postID, len(rawJSON), rawJSON)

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

	var parsed socialPostJSON
	if err := json.Unmarshal([]byte(rawJSON), &parsed); err != nil {
		fail(fmt.Sprintf("failed to parse agent JSON response: %s", rawJSON), err)
		return
	}
	log.Printf("[social] id=%d parsed post: title=%q, caption=%d chars, image_prompt=%d chars",
		postID, parsed.Title, len(parsed.Caption), len(parsed.ImagePrompt))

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
	if imgErr != nil {
		fail("DALL-E image generation failed", imgErr)
		return
	}
	if len(imgResp.Data) == 0 {
		fail("DALL-E returned no images", fmt.Errorf("empty data"))
		return
	}
	imageURL := imgResp.Data[0].URL
	log.Printf("[social] id=%d DALL-E image URL: %.100s", postID, imageURL)

	fetchCtx, fetchCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer fetchCancel()
	req, _ := http.NewRequestWithContext(fetchCtx, http.MethodGet, imageURL, nil)
	httpResp, fetchErr := http.DefaultClient.Do(req)
	if fetchErr != nil {
		fail("failed to fetch image bytes", fetchErr)
		return
	}
	defer httpResp.Body.Close()
	imgBytes, readErr := io.ReadAll(httpResp.Body)
	if readErr != nil {
		fail("failed to read image bytes", readErr)
		return
	}
	imageBase64 := base64.StdEncoding.EncodeToString(imgBytes)
	log.Printf("[social] id=%d image fetched and encoded (%d bytes → %d base64 chars)", postID, len(imgBytes), len(imageBase64))

	if dbErr := db.FinalizeSocialMediaPost(postID, parsed.Title, parsed.Caption, parsed.ImagePrompt, imageURL, imageBase64, "completed"); dbErr != nil {
		fail("failed to finalize post", dbErr)
		return
	}
	log.Printf("[social] id=%d completed", postID)
	actions.RecordAgentAction(db, agentCfg, companyID, "Social Media Agent")
}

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

		go RunSocialPostGeneration(db, agentCfg, appCfg, user.ID, company.ID, body.Platform)
	}
}

func GenerateSocialPost2(db *database.Service, agentCfg *config.AgentsConfig, appCfg *config.AppConfig) gin.HandlerFunc {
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

		post := &models.SocialMediaPost{
			UserID:    user.ID,
			CompanyID: company.ID,
			Platform:  body.Platform,
			Status:    "ongoing",
		}
		if err := db.CreateSocialMediaPost(post); err != nil {
			log.Printf("[social2] db error creating entry: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create social media post entry"})
			return
		}

		log.Printf("[social2] created entry id=%d for company=%s, starting background generation", post.ID, companyID)
		c.JSON(http.StatusAccepted, gin.H{"id": post.ID, "status": "ongoing"})

		go func(postID int64, userSnapshot models.User, companySnapshot models.Company, platform string) {
			fail := func(msg string, err error) {
				log.Printf("[social2] id=%d error: %s: %v", postID, msg, err)
				if dbErr := db.FinalizeSocialMediaPost(postID, "", "", "", "", "", "failed"); dbErr != nil {
					log.Printf("[social2] id=%d failed to mark as failed: %v", postID, dbErr)
				}
			}

			var brandingDoc, companyContext string
			companyDoc, docErr := db.GetCompanyDoc(companyID, userSnapshot.ID)
			if docErr == nil {
				brandingDoc = companyDoc.BrandingDoc
				companyContext = companyDoc.About + "\n" + companyDoc.CompanyIdea
				log.Printf("[social2] id=%d company doc loaded (branding=%d chars, context=%d chars)", postID, len(brandingDoc), len(companyContext))
			} else {
				companyContext = companySnapshot.Description
				log.Printf("[social2] id=%d no company doc found, using company description", postID)
			}

			var plan string
			cachedPlan, planErr := db.GetAgentPlan(companyID, userSnapshot.ID, "social_media")
			if planErr == nil {
				log.Printf("[social2] id=%d using cached social_media plan (%d chars)", postID, len(cachedPlan.Plan))
				plan = cachedPlan.Plan
			} else {
				log.Printf("[social2] id=%d calling orchestrator to build social media plan...", postID)
				var orchErr error
				plan, orchErr = a2a.CallOrchestrator("social_media", companyContext, brandingDoc)
				if orchErr != nil {
					fail("orchestrator failed", orchErr)
					return
				}
				log.Printf("[social2] id=%d social media plan ready (%d chars), caching...", postID, len(plan))
				agentPlan := &models.AgentPlan{
					UserID:    userSnapshot.ID,
					CompanyID: companySnapshot.ID,
					Type:      "social_media",
					Plan:      plan,
				}
				if err := db.CreateAgentPlan(agentPlan); err != nil {
					log.Printf("[social2] id=%d warning: failed to cache plan: %v", postID, err)
				} else {
					log.Printf("[social2] id=%d plan created and cached (id=%d)", postID, agentPlan.ID)
				}
			}

			planID := uuid.New().String()
			log.Printf("[social2] id=%d calling social agent (plan_id=%s)...", postID, planID)
			rawJSON, agentErr := a2a.CallSocialAgent(planID, plan, brandingDoc, companyID, platform)
			if agentErr != nil {
				fail("social agent failed", agentErr)
				return
			}
			log.Printf("[social2] id=%d social agent response (%d chars): %.200s", postID, len(rawJSON), rawJSON)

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

			var parsed socialPostJSON
			if err := json.Unmarshal([]byte(rawJSON), &parsed); err != nil {
				fail(fmt.Sprintf("failed to parse agent JSON response: %s", rawJSON), err)
				return
			}

			searchQuery := parsed.SearchQuery
			if searchQuery == "" {
				searchQuery = parsed.Title
			}
			log.Printf("[social2] id=%d searching Pexels for %q", postID, searchQuery)

			imageURL, pexErr := pexelsSearch(searchQuery)
			if pexErr != nil {
				fail("pexels search failed", pexErr)
				return
			}
			log.Printf("[social2] id=%d Pexels image URL: %.100s", postID, imageURL)

			if dbErr := db.FinalizeSocialMediaPost(postID, parsed.Title, parsed.Caption, parsed.ImagePrompt, imageURL, "", "completed"); dbErr != nil {
				fail("failed to finalize post", dbErr)
				return
			}
			log.Printf("[social2] id=%d completed (pexels)", postID)
			actions.RecordAgentAction(db, agentCfg, companySnapshot.ID, "Social Media Agent")
		}(post.ID, user, company, body.Platform)
	}
}

func ListSocialPosts(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")
		if _, err := db.GetCompanyByID(companyID, user.ID); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "company not found"})
			return
		}

		posts, err := db.GetSocialMediaPostsByCompany(companyID, user.ID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch social media posts"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"count": len(posts), "posts": posts})
	}
}

func GetSocialPost(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")
		postID := c.Param("postId")

		post, err := db.GetSocialMediaPostByID(postID, companyID, user.ID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "social media post not found"})
			return
		}

		c.JSON(http.StatusOK, post)
	}
}
