package build

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/crypto"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/gitea"
	"founders-toolkit-api/internal/response"
	"founders-toolkit-api/models"
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ticketRe parses [TYPE:IDENTIFIER] from an issue title.
var ticketRe = regexp.MustCompile(`\[([A-Z]+):([^\]]+)\]`)

func giteaClient(appCfg *config.AppConfig) *gitea.Client {
	return gitea.NewClient(
		appCfg.Gitea.URL,
		os.Getenv("GITEA_TOKEN"),
		appCfg.Gitea.Org,
	)
}

func FormatIDEA(company models.Company) string {
	desc := company.Description
	if desc == "" {
		desc = "Not specified."
	}
	return fmt.Sprintf(`# %s

## What this MVP should do

%s

## Core user flows

Not specified — extract from the description above.

## Must-have features

Not specified — extract from the description above.

## Out of scope for MVP

Not specified — use your judgment for MVP scope.

## Known external services

Not specified — extract from the description above.

## Design preferences

Not specified — use clean, modern defaults.
`, company.Name, desc)
}

// TriggerBuild handles POST /companies/:id/build (where :id is the company slug).
func TriggerBuild(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		slug := c.Param("id")

		company, err := db.FindCompanyBySlug(slug)
		fmt.Println("slug", slug)
		if err != nil {
			response.Respond(c, http.StatusNotFound, "[TriggerBuild] Company not found", nil)
			return
		}
		if company.UserID != user.ID {
			response.Respond(c, http.StatusForbidden, "Forbidden", nil)
			return
		}

		active, err := db.HasActiveBuildTask(slug)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to check build status", nil)
			return
		}
		if active {
			response.Respond(c, http.StatusConflict, "A build is already in progress for this company", nil)
			return
		}

		gc := giteaClient(appCfg)
		ctx := c.Request.Context()

		log.Printf("[build] ForkTemplate start: slug=%s owner=%s repo=%s org=%s url=%s token_set=%v",
			slug, appCfg.Gitea.TemplateOwner, appCfg.Gitea.TemplateRepo, appCfg.Gitea.Org,
			appCfg.Gitea.URL, os.Getenv("GITEA_TOKEN") != "")

		repoURL, repoCreated, err := gc.ForkTemplate(ctx, slug, appCfg.Gitea.TemplateOwner, appCfg.Gitea.TemplateRepo)
		if err != nil {
			log.Printf("[build] ForkTemplate error for slug=%s: %v", slug, err)
			response.Respond(c, http.StatusInternalServerError, err.Error(), nil)
			return
		}
		log.Printf("[build] ForkTemplate success: repoURL=%s created=%v", repoURL, repoCreated)

		// If the repo was just created, Gitea initialises it asynchronously — wait for it to be ready.
		if repoCreated {
			time.Sleep(3 * time.Second)
		}

		if err := gc.EnsureLabels(ctx, slug); err != nil {
			log.Printf("[build] EnsureLabels warning for slug=%s: %v", slug, err)
		}

		ideaContent := FormatIDEA(company)
		log.Printf("[build] WriteFile IDEA.md for slug=%s (%d bytes)", slug, len(ideaContent))
		var writeErr error
		for attempt := 1; attempt <= 3; attempt++ {
			writeErr = gc.WriteFile(ctx, slug, "IDEA.md", ideaContent, "Add IDEA.md with project requirements")
			if writeErr == nil {
				break
			}
			log.Printf("[build] WriteFile attempt %d failed for slug=%s: %v", attempt, slug, writeErr)
			if attempt < 3 {
				time.Sleep(2 * time.Second)
			}
		}
		if writeErr != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to write IDEA.md: "+writeErr.Error(), nil)
			return
		}

		hash := sha256.Sum256([]byte(ideaContent))
		ideaHash := fmt.Sprintf("%x", hash)

		task := models.BuildTask{
			ID:          uuid.New().String(),
			CompanyID:   company.ID,
			CompanySlug: slug,
			RepoURL:     repoURL,
			Status:      "queued",
			IdeaHash:    ideaHash,
			MaxRetries:  3,
		}
		if err := db.CreateBuildTask(&task); err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to queue build", nil)
			return
		}

		response.Respond(c, http.StatusAccepted, "Build queued", gin.H{"task_id": task.ID})
	}
}

// UpdateIdea handles PATCH /companies/:id/idea.
func UpdateIdea(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		slug := c.Param("id")

		company, err := db.FindCompanyBySlug(slug)
		if err != nil {
			response.Respond(c, http.StatusNotFound, "Company not found", nil)
			return
		}
		if company.UserID != user.ID {
			response.Respond(c, http.StatusForbidden, "Forbidden", nil)
			return
		}

		var body struct {
			Description string `json:"description" binding:"required"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		company.Description = body.Description
		ideaContent := FormatIDEA(company)

		gc := giteaClient(appCfg)
		ctx := c.Request.Context()

		if err := gc.WriteFile(ctx, slug, "IDEA.md", ideaContent, "Update IDEA.md"); err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to update IDEA.md", nil)
			return
		}

		hash := sha256.Sum256([]byte(ideaContent))
		ideaHash := fmt.Sprintf("%x", hash)

		task, err := db.GetLatestBuildTask(slug)
		if err == nil {
			task.IdeaHash = ideaHash
			_ = db.UpdateBuildTask(&task)
		}

		response.Respond(c, http.StatusOK, "Idea updated", nil)
	}
}

// GetBuildStatus handles GET /companies/:id/build/status.
func GetBuildStatus(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		slug := c.Param("id")

		company, err := db.FindCompanyBySlug(slug)
		if err != nil {
			response.Respond(c, http.StatusNotFound, "Company not found", nil)
			return
		}
		if company.UserID != user.ID {
			response.Respond(c, http.StatusForbidden, "Forbidden", nil)
			return
		}

		task, err := db.GetLatestBuildTask(slug)
		if err != nil {
			response.Respond(c, http.StatusNotFound, "No build found", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Build status", task)
	}
}

// ListBuildIssues handles GET /companies/:id/build/issues.
func ListBuildIssues(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		slug := c.Param("id")

		company, err := db.FindCompanyBySlug(slug)
		if err != nil {
			response.Respond(c, http.StatusNotFound, "[find company] Company not found", nil)
			return
		}
		if company.UserID != user.ID {
			response.Respond(c, http.StatusForbidden, "Forbidden", nil)
			return
		}

		gc := giteaClient(appCfg)
		issues, err := gc.ListIssues(c.Request.Context(), slug, "all")
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to fetch issues", nil)
			return
		}

		prefix := "[" + slug + "]"
		type ticketOut struct {
			ID        int64    `json:"id"`
			Type      string   `json:"type"`
			Key       string   `json:"key"`
			Milestone string   `json:"milestone"`
			Title     string   `json:"title"`
			Body      string   `json:"body"`
			Labels    []string `json:"labels"`
			Status    string   `json:"status"`
		}
		var tickets []ticketOut
		for _, issue := range issues {
			if !strings.HasPrefix(issue.Title, prefix) {
				continue
			}

			ticketType := "unknown"
			key := ""
			milestone := ""

			// Parse new-format [TYPE:KEY] and optional [MILESTONE].
			matches := ticketRe.FindAllStringSubmatch(issue.Title, -1)
			for _, m := range matches {
				switch m[1] {
				case "ENV", "APPROVAL":
					ticketType = m[1]
					key = m[2]
				default:
					// Third bracketed segment is the milestone.
					if ticketType != "unknown" && milestone == "" {
						milestone = m[2]
					}
				}
			}

			// Backward compat: old lowercase format.
			if ticketType == "unknown" {
				if strings.Contains(issue.Title, "[env]") {
					ticketType = "ENV"
				} else if strings.Contains(issue.Title, "[approval]") {
					ticketType = "APPROVAL"
				}
			}

			labelNames := make([]string, len(issue.Labels))
			for i, l := range issue.Labels {
				labelNames[i] = l.Name
			}

			status := "OPEN"
			if issue.State == "closed" {
				status = "COMPLETED"
			}

			tickets = append(tickets, ticketOut{
				ID:        issue.ID,
				Type:      ticketType,
				Key:       key,
				Milestone: milestone,
				Title:     issue.Title,
				Body:      issue.Body,
				Labels:    labelNames,
				Status:    status,
			})
		}

		response.Respond(c, http.StatusOK, "Issues fetched", tickets)
	}
}

// SetRevision handles PUT /companies/:id/build/revision.
// Writes REVISION.md to the Gitea repo. The agent reads and deletes it on next session start.
func SetRevision(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		slug := c.Param("id")

		company, err := db.FindCompanyBySlug(slug)
		if err != nil {
			response.Respond(c, http.StatusNotFound, "Company not found", nil)
			return
		}
		if company.UserID != user.ID {
			response.Respond(c, http.StatusForbidden, "Forbidden", nil)
			return
		}

		var body struct {
			Revision string `json:"revision" binding:"required"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		gc := giteaClient(appCfg)
		if err := gc.WriteFile(c.Request.Context(), slug, "REVISION.md", body.Revision, "Add revision instructions"); err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to write revision: "+err.Error(), nil)
			return
		}

		response.Respond(c, http.StatusOK, "Revision saved", nil)
	}
}

// RespondToIssue handles POST /companies/:id/build/issues/:issueId/respond.
func RespondToIssue(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		slug := c.Param("id")
		issueIDStr := c.Param("issueId")

		company, err := db.FindCompanyBySlug(slug)
		if err != nil {
			response.Respond(c, http.StatusNotFound, "Company not found", nil)
			return
		}
		if company.UserID != user.ID {
			response.Respond(c, http.StatusForbidden, "Forbidden", nil)
			return
		}

		issueID, err := strconv.ParseInt(issueIDStr, 10, 64)
		if err != nil {
			response.Respond(c, http.StatusBadRequest, "Invalid issue ID", nil)
			return
		}

		var body struct {
			Envs     []map[string]string `json:"envs"`
			Decision string              `json:"decision"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		gc := giteaClient(appCfg)
		ctx := c.Request.Context()

		var commentBody string
		var addLabels, removeLabels []string

		if len(body.Envs) > 0 {
			// Encrypt env values if HMAC_SECRET is configured.
			hmacSecret := os.Getenv("HMAC_SECRET")
			if hmacSecret != "" {
				for i, envMap := range body.Envs {
					encrypted := make(map[string]string, len(envMap))
					for k, v := range envMap {
						enc, err := crypto.Encrypt(v, hmacSecret)
						if err != nil {
							response.Respond(c, http.StatusInternalServerError, "Failed to encrypt value", nil)
							return
						}
						encrypted[k] = enc
					}
					body.Envs[i] = encrypted
				}
			}
			b, _ := json.Marshal(map[string]any{"envs": body.Envs})
			commentBody = string(b)
			addLabels = []string{"inputed"}
			removeLabels = []string{"requested"}
		} else if body.Decision != "" {
			b, _ := json.Marshal(map[string]any{"decision": body.Decision})
			commentBody = string(b)
			if body.Decision == "approved" {
				addLabels = []string{"approved"}
				removeLabels = []string{"pending"}
			} else {
				addLabels = []string{"rejected"}
				removeLabels = []string{"pending"}
			}
		} else {
			response.Respond(c, http.StatusBadRequest, "Provide envs or decision", nil)
			return
		}

		if err := gc.PostComment(ctx, slug, issueID, commentBody); err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to post response", nil)
			return
		}

		if err := gc.UpdateIssueLabels(ctx, slug, issueID, addLabels, removeLabels); err != nil {
			// Non-fatal
		}

		response.Respond(c, http.StatusOK, "Response submitted", nil)
	}
}
