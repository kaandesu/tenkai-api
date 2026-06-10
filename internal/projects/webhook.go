package projects

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	gh "founders-toolkit-api/internal/github"
	"founders-toolkit-api/internal/response"
	"founders-toolkit-api/models"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// postProjectMessage drops an assistant message into the project's chat thread
// so push-triggered auto-deploys (and credit pauses) are visible to the user.
func postProjectMessage(db *database.Service, p *models.Project, content string) {
	if err := db.SaveTenkaiMessage(&models.TenkaiMessage{
		UserID: p.UserID, ProjectID: &p.ID, Role: "assistant", Content: content,
	}); err != nil {
		log.Printf("[webhook] post chat message for %s failed: %v", p.Slug, err)
	}
}

// pushPayload is the minimal slice of GitHub's push event we need to route a
// redeploy: which repo, which branch, and (for logging) the new HEAD.
type pushPayload struct {
	Ref        string `json:"ref"` // refs/heads/<branch>
	After      string `json:"after"`
	Repository struct {
		ID       int64  `json:"id"`
		FullName string `json:"full_name"`
	} `json:"repository"`
	Installation struct {
		ID int64 `json:"id"`
	} `json:"installation"`
}

// GithubWebhook handles POST /github/webhook. GitHub delivers push events for
// every repo the App is installed on to this one URL. We verify the signature,
// route the push to the matching project(s), and queue an agentless auto-sync
// for those that opted in and pushed to their deployed branch. Always returns
// 200 quickly — the actual merge+deploy runs async in the supervisor.
func GithubWebhook(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		client := gh.Shared()
		if client == nil || client.WebhookSecret() == "" {
			// App/webhook not configured — accept silently so GitHub doesn't retry.
			response.Respond(c, http.StatusOK, "ignored", nil)
			return
		}

		body, err := io.ReadAll(c.Request.Body)
		if err != nil {
			response.Respond(c, http.StatusBadRequest, "could not read body", nil)
			return
		}

		if !validSignature(body, c.GetHeader("X-Hub-Signature-256"), client.WebhookSecret()) {
			response.Respond(c, http.StatusUnauthorized, "invalid signature", nil)
			return
		}

		// Only push events trigger a sync; ack everything else.
		if c.GetHeader("X-GitHub-Event") != "push" {
			response.Respond(c, http.StatusOK, "ignored", nil)
			return
		}

		var payload pushPayload
		if err := json.Unmarshal(body, &payload); err != nil {
			response.Respond(c, http.StatusBadRequest, "invalid payload", nil)
			return
		}

		branch, ok := branchFromRef(payload.Ref)
		if !ok {
			// Tag push or non-branch ref — nothing to deploy.
			response.Respond(c, http.StatusOK, "ignored", nil)
			return
		}

		projects, err := db.GetProjectsByGithubRepoID(payload.Repository.ID)
		if err != nil {
			log.Printf("[webhook] lookup repo %d failed: %v", payload.Repository.ID, err)
			response.Respond(c, http.StatusOK, "ignored", nil)
			return
		}

		cost := AutoSyncCost(appCfg)
		queued := 0
		for i := range projects {
			p := projects[i]
			if !p.AutoSyncEnabled {
				continue
			}
			deployedBranch := p.DefaultBranch
			if deployedBranch == "" {
				deployedBranch = "main"
			}
			if branch != deployedBranch {
				continue
			}
			// Coalesce: if a build or deploy is already in flight for this
			// project, skip — the running task picks up the newest HEAD.
			if active, _ := db.HasActiveBuildTask(p.Slug); active {
				continue
			}
			if active, _ := db.HasActiveDeployTask(p.Slug); active {
				continue
			}
			// Charge per auto-deploy. If the user can't afford it, skip and tell
			// them in chat — don't deploy for free.
			if err := db.ChargeCredits(p.UserID, cost, "auto_sync", p.Slug, &p.ID); err != nil {
				if errors.Is(err, database.ErrInsufficientCredits) {
					postProjectMessage(db, &p, fmt.Sprintf(
						"I saw a new commit on `%s` for **%s**, but you're out of credits so I paused auto-deploy. Top up and push again, or redeploy manually.",
						branch, p.Name,
					))
				} else {
					log.Printf("[webhook] charge auto-sync for %s failed: %v", p.Slug, err)
				}
				continue
			}
			if err := queueAutoSync(db, &p); err != nil {
				log.Printf("[webhook] queue auto-sync for %s failed: %v", p.Slug, err)
				_ = db.AddCredits(p.UserID, cost, "refund", "auto_sync_queue_failed:"+p.Slug, &p.ID)
				continue
			}
			postProjectMessage(db, &p, fmt.Sprintf(
				"🚀 New commit on `%s` — auto-deploying **%s** (−%d cr).\n\n<deploy_card>{\"slug\":\"%s\"}</deploy_card>",
				branch, p.Name, cost, p.Slug,
			))
			log.Printf("[webhook] auto-sync queued for %s (repo %s @ %.8s)", p.Slug, payload.Repository.FullName, payload.After)
			queued++
		}

		response.Respond(c, http.StatusOK, "ok", gin.H{"queued": queued})
	}
}

// validSignature verifies GitHub's X-Hub-Signature-256 header (sha256=<hex>)
// against an HMAC-SHA256 of the raw body keyed by the webhook secret.
func validSignature(body []byte, header, secret string) bool {
	const prefix = "sha256="
	if !strings.HasPrefix(header, prefix) {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := mac.Sum(nil)
	got, err := hex.DecodeString(strings.TrimPrefix(header, prefix))
	if err != nil {
		return false
	}
	return hmac.Equal(expected, got)
}

// branchFromRef extracts the branch name from a refs/heads/<branch> ref.
func branchFromRef(ref string) (string, bool) {
	const prefix = "refs/heads/"
	if !strings.HasPrefix(ref, prefix) {
		return "", false
	}
	return strings.TrimPrefix(ref, prefix), true
}
