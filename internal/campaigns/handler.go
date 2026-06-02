package campaigns

import (
	"context"
	"encoding/json"
	"fmt"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/models"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nlpodyssey/openai-agents-go/agents"
)

type campaignBody struct {
	Name      string   `json:"name"`
	Brief     string   `json:"brief"`
	Voice     string   `json:"voice"`
	Platforms []string `json:"platforms"`
}

func platformsJSON(platforms []string) models.JSONB {
	if platforms == nil {
		platforms = []string{}
	}
	b, _ := json.Marshal(platforms)
	return models.JSONB(b)
}

func CreateCampaign(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)
		companyID := c.Param("id")

		company, err := db.GetCompanyByID(companyID, user.ID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "company not found"})
			return
		}

		var body campaignBody
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
			return
		}

		campaign := &models.Campaign{
			UserID:    user.ID,
			CompanyID: company.ID,
			Name:      body.Name,
			Brief:     body.Brief,
			Voice:     body.Voice,
			Platforms: platformsJSON(body.Platforms),
			Status:    "draft",
		}
		if err := db.CreateCampaign(campaign); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create campaign"})
			return
		}
		c.JSON(http.StatusCreated, campaign)
	}
}

func ListCampaigns(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)
		companyID := c.Param("id")

		campaigns, err := db.GetCampaignsByCompany(companyID, user.ID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch campaigns"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"count": len(campaigns), "campaigns": campaigns})
	}
}

func UpdateCampaign(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)
		companyID := c.Param("id")
		campaignID := c.Param("campaignId")

		var body campaignBody
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
			return
		}

		fields := map[string]any{
			"name":      body.Name,
			"brief":     body.Brief,
			"voice":     body.Voice,
			"platforms": platformsJSON(body.Platforms),
		}
		if err := db.UpdateCampaign(campaignID, companyID, user.ID, fields); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update campaign"})
			return
		}

		campaign, err := db.GetCampaignByID(campaignID, companyID, user.ID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "campaign not found"})
			return
		}
		c.JSON(http.StatusOK, campaign)
	}
}

func DeleteCampaign(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)
		companyID := c.Param("id")
		campaignID := c.Param("campaignId")

		if err := db.DeleteCampaign(campaignID, companyID, user.ID); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete campaign"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "deleted"})
	}
}

func ListArtifacts(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)
		companyID := c.Param("id")
		campaignID := c.Query("campaign_id")
		platform := c.Query("platform")

		artifacts, err := db.GetSocialArtifactsByCompany(companyID, user.ID, campaignID, platform)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch artifacts"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"count": len(artifacts), "artifacts": artifacts})
	}
}

// MarkArtifactPublished records that the user has externally published this
// artifact. There's no real way to verify a manual upload — this just stamps
// the row so the UI can show a PUBLISHED badge.
func MarkArtifactPublished(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)
		companyID := c.Param("id")
		artifactIDStr := c.Param("artifactId")

		company, err := db.GetCompanyByID(companyID, user.ID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "company not found"})
			return
		}

		var artifactID int64
		if _, err := fmt.Sscanf(artifactIDStr, "%d", &artifactID); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid artifact id"})
			return
		}

		if err := db.MarkArtifactPublished(artifactID, user.ID, company.ID); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to mark published"})
			return
		}

		artifact, err := db.GetSocialArtifactByID(artifactID)
		if err != nil {
			c.JSON(http.StatusOK, gin.H{"status": "published"})
			return
		}
		c.JSON(http.StatusOK, artifact)
	}
}

// ListPublicArtifacts serves the unauthenticated social feed — no user context
// needed, returns completed video/image artifacts with company metadata.
func ListPublicArtifacts(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		rows, err := db.GetPublicArtifacts(50)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch artifacts"})
			return
		}
		if rows == nil {
			rows = []database.PublicArtifactRow{}
		}
		c.JSON(http.StatusOK, gin.H{"count": len(rows), "artifacts": rows})
	}
}

const briefInstructions = `You are a brand strategist helping a startup founder set up a social media campaign.

Given company context and an optional direction from the founder, propose a campaign direction, voice, and brief. If the founder did not provide a direction, invent a strong, specific one based on the company context.

Output ONLY this JSON object — no markdown fences, no preamble:
{
  "direction": "a short strategic angle for this campaign (1 sentence, e.g. 'Push waitlist signups from builders who care about speed')",
  "voice": "a short description of the tone/voice for this campaign (1 sentence, e.g. 'Confident, founder-led, building-in-public with a touch of humor')",
  "brief": "a concrete 2-3 sentence campaign brief: what to emphasize, the angle, and the goal"
}`

type briefBody struct {
	Direction string `json:"direction"`
}

type briefResult struct {
	Direction string `json:"direction"`
	Voice     string `json:"voice"`
	Brief     string `json:"brief"`
}

// GenerateBrief returns an AI-suggested voice + brief for the campaign wizard.
// Read-only — does not write to the DB.
func GenerateBrief(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)
		companyID := c.Param("id")

		company, err := db.GetCompanyByID(companyID, user.ID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "company not found"})
			return
		}

		var body briefBody
		_ = c.ShouldBindJSON(&body)

		var contextBlock strings.Builder
		contextBlock.WriteString("Company: " + company.Name + "\n")
		if company.Description != "" {
			contextBlock.WriteString("Description: " + company.Description + "\n")
		}
		if doc, err := db.GetCompanyDoc(companyID, user.ID); err == nil {
			if doc.CompanyIdea != "" {
				contextBlock.WriteString("What they're building: " + doc.CompanyIdea + "\n")
			}
			if doc.BrandVibe != "" {
				contextBlock.WriteString("Brand vibe: " + doc.BrandVibe + "\n")
			}
		}
		if body.Direction != "" {
			contextBlock.WriteString("Founder's direction: " + body.Direction + "\n")
		}

		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()

		agent := agents.New("Campaign Brief Writer").
			WithInstructions(briefInstructions).
			WithModel("gpt-4.1-mini")

		result, err := agents.Run(ctx, agent, contextBlock.String())
		if err != nil {
			log.Printf("[campaigns] brief generation failed: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate brief"})
			return
		}

		raw, _ := result.FinalOutput.(string)
		parsed, err := parseBrief(raw)
		if err != nil {
			log.Printf("[campaigns] brief parse failed: %v (raw=%.200s)", err, raw)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to parse brief"})
			return
		}
		c.JSON(http.StatusOK, parsed)
	}
}

func parseBrief(raw string) (briefResult, error) {
	var res briefResult
	cleaned := stripFences(raw)
	err := json.Unmarshal([]byte(cleaned), &res)
	return res, err
}

// GenerateCampaign kicks off generation for every platform on the campaign.
func GenerateCampaign(db *database.Service, agentCfg *config.AgentsConfig, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)
		companyID := c.Param("id")
		campaignID := c.Param("campaignId")

		company, err := db.GetCompanyByID(companyID, user.ID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "company not found"})
			return
		}

		campaign, err := db.GetCampaignByID(campaignID, companyID, user.ID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "campaign not found"})
			return
		}

		_ = db.UpdateCampaign(campaignID, companyID, user.ID, map[string]any{"status": "generating"})

		c.JSON(http.StatusAccepted, gin.H{"status": "generating", "campaign_id": campaign.ID})

		go dispatchCampaign(db, agentCfg, appCfg, user.ID, company.ID, campaign)
	}
}
