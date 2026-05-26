package build

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"founders-toolkit-api/internal/companies"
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

// GenerateIDEA builds the IDEA.md content for a build. It ensures the company
// has a structured idea_json (generating from the raw idea and persisting it
// when missing), then renders a structured brief from it. On any failure it
// falls back to the raw company_idea so IDEA.md is never empty.
func GenerateIDEA(ctx context.Context, db *database.Service, companyID string, userID int64, doc models.CompanyDoc) string {
	log.Printf("[build] GenerateIDEA company=%q idea=%q", doc.CompanyName, doc.CompanyIdea)

	if len(doc.IdeaJSON) == 0 || string(doc.IdeaJSON) == "null" {
		if strings.TrimSpace(doc.CompanyIdea) != "" {
			if generated, err := companies.GenerateIdeaJSONFromIdea(doc.CompanyIdea); err != nil {
				log.Printf("[build] idea_json generation failed for company=%s: %v", companyID, err)
			} else {
				if saveErr := db.UpdateCompanyDocIdeaJSON(companyID, userID, generated); saveErr != nil {
					log.Printf("[build] persist idea_json failed for company=%s: %v", companyID, saveErr)
				}
				doc.IdeaJSON = generated
			}
		}
	}

	if len(doc.IdeaJSON) > 0 && string(doc.IdeaJSON) != "null" {
		var idea companies.IdeaJSON
		if err := json.Unmarshal(doc.IdeaJSON, &idea); err != nil {
			log.Printf("[build] idea_json unmarshal failed for company=%s: %v", companyID, err)
		} else if md := renderIdeaMarkdown(idea, doc.CompanyName); md != "" {
			return md
		}
	}

	return doc.CompanyIdea
}

// TriggerBuild handles POST /companies/:id/build (where :id is the company slug).
func TriggerBuild(db *database.Service, appCfg *config.AppConfig, agentCfg *config.AgentsConfig) gin.HandlerFunc {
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

		// Check credits before doing any work — but only deduct after the build is queued.
		agent := agentCfg.FindAgentByID("fullstack-agent")
		if agent == nil {
			response.Respond(c, http.StatusInternalServerError, "Agent configuration not found", nil)
			return
		}
		if user.Credits < int64(agent.Cost) {
			c.JSON(http.StatusPaymentRequired, gin.H{
				"error":     "insufficient credits",
				"required":  agent.Cost,
				"available": user.Credits,
			})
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

		// Fetch idea content early so we can (a) check for idea-change and (b) reuse below.
		companyID := fmt.Sprintf("%d", company.ID)
		companyDoc, _ := db.GetCompanyDoc(companyID, user.ID)
		ideaContent := GenerateIDEA(c.Request.Context(), db, companyID, user.ID, companyDoc)
		ideaHash := fmt.Sprintf("%x", sha256.Sum256([]byte(ideaContent)))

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

		gc.PingRepo(ctx, slug)

		if err := gc.EnsureLabels(ctx, slug); err != nil {
			log.Printf("[build] EnsureLabels warning for slug=%s: %v", slug, err)
		}
		log.Printf("[build] WriteFile IDEA.md for slug=%s (%d bytes)", slug, len(ideaContent))
		if writeErr := gc.WriteFile(ctx, slug, "IDEA.md", ideaContent, "Add IDEA.md with project requirements"); writeErr != nil {
			log.Printf("[build] WriteFile failed for slug=%s: %v", slug, writeErr)
			response.Respond(c, http.StatusInternalServerError, "Failed to write IDEA.md: "+writeErr.Error(), nil)
			return
		}

		// Brand identity is optional — skip when none has been applied, and never
		// fail the build if writing it errors.
		if strings.TrimSpace(companyDoc.BrandingDoc) != "" {
			if writeErr := gc.WriteFile(ctx, slug, "BRANDING.md", companyDoc.BrandingDoc, "Add BRANDING.md with brand identity"); writeErr != nil {
				log.Printf("[build] WriteFile BRANDING.md failed for slug=%s: %v", slug, writeErr)
			}
		}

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

		// Deduct credits only now that the build is successfully queued.
		if err := db.DeductUserCredits(user.ID, agent.Cost); err != nil {
			log.Printf("[build] credit deduction failed for user=%d slug=%s: %v", user.ID, slug, err)
			// Build is already queued — log but don't fail the response.
		}

		// Generate product plan asynchronously so the client gets the 202 immediately.
		go func() {
			bgCtx := context.Background()
			apiKey := os.Getenv("ANTHROPIC_API_KEY")
			productPlan, planErr := generateProductPlan(bgCtx, ideaContent, slug, apiKey)
			if planErr != nil {
				log.Printf("[build] product plan generation failed for slug=%s: %v", slug, planErr)
				return
			}
			planBytes, _ := json.MarshalIndent(productPlan, "", "  ")
			if writeErr := gc.WriteFile(bgCtx, slug, ".plan/product-plan.json", string(planBytes), "Add product plan"); writeErr != nil {
				log.Printf("[build] WriteFile product-plan.json failed for slug=%s: %v", slug, writeErr)
			}
			task.Plan = models.JSONB(planBytes)
			if updateErr := db.UpdateBuildTask(&task); updateErr != nil {
				log.Printf("[build] UpdateBuildTask plan failed for slug=%s: %v", slug, updateErr)
			}
			log.Printf("[build] product plan written for slug=%s", slug)
		}()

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

		companyID := fmt.Sprintf("%d", company.ID)
		companyDoc, _ := db.GetCompanyDoc(companyID, user.ID)
		// The user changed the idea text, so any existing idea_json is stale —
		// clear it to force regeneration from the new description.
		companyDoc.CompanyIdea = body.Description
		companyDoc.IdeaJSON = nil
		ideaContent := GenerateIDEA(c.Request.Context(), db, companyID, user.ID, companyDoc)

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

// buildStatusResponse is the enriched shape returned by GetBuildStatus.
type buildStatusResponse struct {
	ID               string           `json:"id"`
	Status           string           `json:"status"`
	ErrorMsg         string           `json:"error_msg,omitempty"`
	ProductVision    string           `json:"product_vision,omitempty"`
	Features         []ProductFeature `json:"features,omitempty"`
	PrimaryFlow      []string         `json:"primary_flow,omitempty"`
	KeyDecisions     []string         `json:"key_decisions,omitempty"`
	CurrentMilestone string           `json:"current_milestone,omitempty"`
	Milestones       []milestoneStatus `json:"milestones,omitempty"`
	BlockedOn        []string         `json:"blocked_on,omitempty"`
	UpdatedAt        string           `json:"updated_at"`
}

type milestoneStatus struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Owner  string `json:"owner,omitempty"`
	Status string `json:"status"`
	Agent  string `json:"agent,omitempty"`
	Notes  string `json:"notes,omitempty"`
}

// agentProgress mirrors the supervisor's Progress struct for JSON unmarshalling.
type agentProgress struct {
	CurrentMilestone string                     `json:"current_milestone"`
	Milestones       map[string]milestoneDetail `json:"milestones"`
	BlockedOn        []string                   `json:"blocked_on"`
}

type milestoneDetail struct {
	Status string `json:"status"`
	Agent  string `json:"agent"`
	Notes  string `json:"notes"`
}

// agentPlan mirrors the supervisor's Plan struct for JSON unmarshalling.
type agentPlan struct {
	Milestones []agentMilestone `json:"milestones"`
}

type agentMilestone struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Owner string `json:"owner"`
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

		out := buildStatusResponse{
			ID:        task.ID,
			Status:    task.Status,
			ErrorMsg:  task.ErrorMsg,
			UpdatedAt: task.UpdatedAt.UTC().Format(time.RFC3339),
		}

		// Unmarshal product plan (stored by TriggerBuild).
		var productPlan ProductPlan
		if len(task.Plan) > 0 {
			if err := json.Unmarshal(task.Plan, &productPlan); err == nil {
				out.ProductVision = productPlan.ProductVision
				out.Features = productPlan.Features
				out.PrimaryFlow = productPlan.PrimaryFlow
				out.KeyDecisions = productPlan.KeyDecisions
			} else {
				// Fallback: plan may be the old technical milestone format — try that.
				var oldPlan agentPlan
				if json.Unmarshal(task.Plan, &oldPlan) == nil && len(oldPlan.Milestones) > 0 {
					for _, m := range oldPlan.Milestones {
						out.Milestones = append(out.Milestones, milestoneStatus{
							ID:     m.ID,
							Title:  m.Title,
							Owner:  m.Owner,
							Status: "todo",
						})
					}
				}
			}
		}

		// Unmarshal progress (synced from workspace progress.json by watchProgress).
		if len(task.Progress) > 0 {
			var prog agentProgress
			if json.Unmarshal(task.Progress, &prog) == nil {
				out.CurrentMilestone = prog.CurrentMilestone
				out.BlockedOn = prog.BlockedOn

				// Merge milestone progress with plan milestones if we have both.
				if len(productPlan.Features) > 0 || len(out.Milestones) == 0 {
					// Build milestones from the agent's plan embedded in progress keys.
					// progress.json has milestone IDs as keys; titles come from the workspace
					// plan.json which we don't have here — use IDs as titles fallback.
					for id, detail := range prog.Milestones {
						ms := milestoneStatus{
							ID:     id,
							Title:  id,
							Status: detail.Status,
							Agent:  detail.Agent,
							Notes:  detail.Notes,
						}
						// If we already have a milestone with this ID from the old plan, update it.
						found := false
						for i, existing := range out.Milestones {
							if existing.ID == id {
								out.Milestones[i].Status = detail.Status
								out.Milestones[i].Agent = detail.Agent
								out.Milestones[i].Notes = detail.Notes
								found = true
								break
							}
						}
						if !found {
							out.Milestones = append(out.Milestones, ms)
						}
					}
				}
			}
		}

		response.Respond(c, http.StatusOK, "Build status", out)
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
			Note     string              `json:"note,omitempty"`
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
			comment := map[string]any{"decision": body.Decision}
			if body.Note != "" {
				comment["note"] = body.Note
			}
			b, _ := json.Marshal(comment)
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

// GetBuildHistory handles GET /companies/:id/build/history.
func GetBuildHistory(db *database.Service) gin.HandlerFunc {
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

		tasks, err := db.GetBuildHistory(slug)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to fetch build history", nil)
			return
		}

		type historyItem struct {
			ID          string     `json:"id"`
			Status      string     `json:"status"`
			ErrorMsg    string     `json:"error_msg,omitempty"`
			CreatedAt   string     `json:"created_at"`
			CompletedAt *time.Time `json:"completed_at,omitempty"`
		}
		items := make([]historyItem, len(tasks))
		for i, t := range tasks {
			items[i] = historyItem{
				ID:          t.ID,
				Status:      t.Status,
				ErrorMsg:    t.ErrorMsg,
				CreatedAt:   t.CreatedAt.UTC().Format(time.RFC3339),
				CompletedAt: t.CompletedAt,
			}
		}
		response.Respond(c, http.StatusOK, "Build history", items)
	}
}
