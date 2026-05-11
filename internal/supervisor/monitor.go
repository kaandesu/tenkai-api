package supervisor

import (
	"context"
	"encoding/json"
	"fmt"
	"founders-toolkit-api/internal/crypto"
	"founders-toolkit-api/internal/gitea"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type needsEnv struct {
	Type    string `json:"type"`
	Key     string `json:"key"`
	Reason  string `json:"reason"`
	Service string `json:"service"`
}

type needsApproval struct {
	Type   string `json:"type"`
	Slug   string `json:"slug"`
	Title  string `json:"title"`
	Reason string `json:"reason"`
}

type assessmentFile struct {
	Type               string               `json:"type"`
	EnvVars            []assessmentEnvVar   `json:"env_vars"`
	Approvals          []assessmentApproval `json:"approvals"`
	ThirdPartyServices []thirdPartyService  `json:"third_party_services"`
}

type assessmentEnvVar struct {
	Key                 string `json:"key"`
	Description         string `json:"description"`
	RequiredByMilestone string `json:"required_by_milestone"`
}

type assessmentApproval struct {
	Slug   string `json:"slug"`
	Title  string `json:"title"`
	Reason string `json:"reason"`
}

type thirdPartyService struct {
	Name       string `json:"name"`
	SetupSteps string `json:"setup_steps"`
}

// syncAssessmentIssues creates Gitea issues for any env vars/approvals in af that don't already have one.
func syncAssessmentIssues(ctx context.Context, af assessmentFile, slug string, gc *gitea.Client) error {
	existing, err := gc.ListIssues(ctx, slug, "all")
	if err != nil {
		return fmt.Errorf("list issues: %w", err)
	}

	svcSteps := make(map[string]string, len(af.ThirdPartyServices))
	for _, svc := range af.ThirdPartyServices {
		svcSteps[strings.ToLower(svc.Name)] = svc.SetupSteps
	}

	requestedLabels, _ := gc.GetOrCreateLabelIDs(ctx, slug, []string{"requested"})
	pendingLabels, _ := gc.GetOrCreateLabelIDs(ctx, slug, []string{"pending"})

	for _, ev := range af.EnvVars {
		if issueExistsForKey(existing, "ENV", ev.Key) {
			continue
		}
		milestone := ev.RequiredByMilestone
		var title string
		if milestone != "" {
			title = fmt.Sprintf("[%s][ENV:%s][%s] %s", slug, ev.Key, milestone, ev.Description)
		} else {
			title = fmt.Sprintf("[%s][ENV:%s] %s", slug, ev.Key, ev.Description)
		}
		setupSteps := ""
		for svcName, steps := range svcSteps {
			if strings.Contains(strings.ToLower(ev.Key), svcName) ||
				strings.Contains(svcName, strings.ToLower(strings.Split(ev.Key, "_")[0])) {
				setupSteps = steps
				break
			}
		}
		bodyData := map[string]any{
			"key":                   ev.Key,
			"description":           ev.Description,
			"required_by_milestone": milestone,
		}
		if setupSteps != "" {
			bodyData["setup_steps"] = setupSteps
		}
		bodyJSON, _ := json.MarshalIndent(bodyData, "", "  ")
		if _, err := gc.CreateIssue(ctx, slug, gitea.IssueCreate{
			Title:  title,
			Body:   string(bodyJSON),
			Labels: requestedLabels,
		}); err != nil {
			log.Printf("[monitor] create ENV issue %s: %v", ev.Key, err)
		}
	}

	for _, ap := range af.Approvals {
		if issueExistsForKey(existing, "APPROVAL", ap.Slug) {
			continue
		}
		title := fmt.Sprintf("[%s][APPROVAL:%s] %s", slug, ap.Slug, ap.Title)
		bodyData := map[string]any{
			"slug":   ap.Slug,
			"title":  ap.Title,
			"reason": ap.Reason,
		}
		bodyJSON, _ := json.MarshalIndent(bodyData, "", "  ")
		if _, err := gc.CreateIssue(ctx, slug, gitea.IssueCreate{
			Title:  title,
			Body:   string(bodyJSON),
			Labels: pendingLabels,
		}); err != nil {
			log.Printf("[monitor] create APPROVAL issue %s: %v", ap.Slug, err)
		}
	}
	return nil
}

func issueExistsForKey(issues []gitea.Issue, issueType, key string) bool {
	needle := "[" + issueType + ":" + key + "]"
	for _, issue := range issues {
		if strings.Contains(issue.Title, needle) {
			return true
		}
	}
	return false
}

// watchNeeds scans the .needs/ directory and creates Gitea issues for new files.
func watchNeeds(ctx context.Context, workspaceDir, companySlug string, gc *gitea.Client) {
	needsDir := filepath.Join(workspaceDir, ".needs")
	processingDir := filepath.Join(needsDir, "processing")
	_ = os.MkdirAll(processingDir, 0755)

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			entries, err := os.ReadDir(needsDir)
			if err != nil {
				continue
			}
			for _, entry := range entries {
				if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
					continue
				}
				path := filepath.Join(needsDir, entry.Name())
				data, err := os.ReadFile(path)
				if err != nil {
					continue
				}

				if err := processNeedsFile(ctx, data, companySlug, gc); err != nil {
					log.Printf("[monitor] failed to process needs file %s: %v", entry.Name(), err)
					continue
				}

				// Move to processing so we don't handle it again
				dest := filepath.Join(processingDir, entry.Name())
				_ = os.Rename(path, dest)
			}
		}
	}
}

func processNeedsFile(ctx context.Context, data []byte, slug string, gc *gitea.Client) error {
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("parse needs file: %w", err)
	}

	needsType, _ := raw["type"].(string)
	switch needsType {
	case "env":
		var req needsEnv
		if err := json.Unmarshal(data, &req); err != nil {
			return err
		}
		title := fmt.Sprintf("[%s][env][%s] %s", slug, req.Service, req.Key)
		if req.Service == "" {
			title = fmt.Sprintf("[%s][env] %s", slug, req.Key)
		}
		body := fmt.Sprintf("The build agent needs the environment variable `%s`.\n\nReason: %s\n\nPlease respond with:\n```json\n{\"envs\": [{\""+req.Key+"\": \"your-value-here\"}]}\n```", req.Key, req.Reason)
		labels, _ := gc.GetOrCreateLabelIDs(ctx, slug, []string{"requested"})
		_, err := gc.CreateIssue(ctx, slug, gitea.IssueCreate{
			Title:  title,
			Body:   body,
			Labels: labels,
		})
		return err

	case "approval":
		var req needsApproval
		if err := json.Unmarshal(data, &req); err != nil {
			return err
		}
		title := fmt.Sprintf("[%s][approval] %s", slug, req.Title)
		body := fmt.Sprintf("%s\n\nPlease respond with:\n```json\n{\"decision\": \"approved\"}\n```\nor\n```json\n{\"decision\": \"rejected\"}\n```", req.Reason)
		labels, _ := gc.GetOrCreateLabelIDs(ctx, slug, []string{"pending"})
		_, err := gc.CreateIssue(ctx, slug, gitea.IssueCreate{
			Title:  title,
			Body:   body,
			Labels: labels,
		})
		return err

	case "assessment":
		var af assessmentFile
		if err := json.Unmarshal(data, &af); err != nil {
			return fmt.Errorf("parse assessment: %w", err)
		}
		return processAssessment(ctx, af, slug, gc)

	default:
		return fmt.Errorf("unknown needs type: %s", needsType)
	}
}

func processAssessment(ctx context.Context, af assessmentFile, slug string, gc *gitea.Client) error {
	return syncAssessmentIssues(ctx, af, slug, gc)
}

// pollIssues checks for resolved issues and writes .resolved/ files.
func pollIssues(ctx context.Context, workspaceDir, companySlug string, gc *gitea.Client) {
	resolvedDir := filepath.Join(workspaceDir, ".resolved")
	_ = os.MkdirAll(resolvedDir, 0755)
	envFile := filepath.Join(workspaceDir, ".env")

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			issues, err := gc.ListIssues(ctx, companySlug, "open")
			if err != nil {
				log.Printf("[monitor] list issues error: %v", err)
				continue
			}
			prefix := "[" + companySlug + "]"
			for _, issue := range issues {
				if !strings.HasPrefix(issue.Title, prefix) {
					continue
				}
				handleIssueUpdate(ctx, issue, workspaceDir, envFile, resolvedDir, companySlug, gc)
			}
		}
	}
}

func hasLabel(issue gitea.Issue, name string) bool {
	for _, l := range issue.Labels {
		if l.Name == name {
			return true
		}
	}
	return false
}

func handleIssueUpdate(ctx context.Context, issue gitea.Issue, workspaceDir, envFile, resolvedDir, slug string, gc *gitea.Client) {
	// Support both old format ([env]/[approval]) and new format ([ENV:KEY]/[APPROVAL:SLUG]).
	isEnv := strings.Contains(issue.Title, "[env]") || strings.Contains(issue.Title, "[ENV:")
	isApproval := strings.Contains(issue.Title, "[approval]") || strings.Contains(issue.Title, "[APPROVAL:")

	hmacSecret := os.Getenv("HMAC_SECRET")

	if isEnv && hasLabel(issue, "inputed") {
		comments, err := gc.GetIssueComments(ctx, slug, issue.ID)
		if err != nil || len(comments) == 0 {
			return
		}
		lastComment := comments[len(comments)-1]
		var payload struct {
			Envs []map[string]string `json:"envs"`
		}
		if err := json.Unmarshal([]byte(lastComment.Body), &payload); err != nil {
			return
		}
		for _, envMap := range payload.Envs {
			for key, value := range envMap {
				if key == "" || value == "" {
					continue
				}
				// Decrypt if value was encrypted before storing.
				if crypto.IsEncrypted(value) {
					if hmacSecret == "" {
						log.Printf("[monitor] HMAC_SECRET not set, cannot decrypt value for %s", key)
						continue
					}
					decrypted, err := crypto.Decrypt(value, hmacSecret)
					if err != nil {
						log.Printf("[monitor] decrypt failed for %s: %v", key, err)
						continue
					}
					value = decrypted
				}
				_ = writeEnvVar(envFile, key, value)

				resolved := map[string]any{
					"type":        "env",
					"key":         key,
					"value":       value,
					"resolved_at": time.Now().UTC().Format(time.RFC3339),
				}
				b, _ := json.Marshal(resolved)
				fname := filepath.Join(resolvedDir, "env-"+key+".json")
				_ = os.WriteFile(fname, b, 0644)
			}
		}
		_ = gc.UpdateIssueLabels(ctx, slug, issue.ID, []string{"validated"}, []string{"inputed"})
		_ = gc.CloseIssue(ctx, slug, issue.ID)
		return
	}

	if isApproval {
		if hasLabel(issue, "approved") || hasLabel(issue, "rejected") {
			decision := "approved"
			if hasLabel(issue, "rejected") {
				decision = "rejected"
			}
			approvalSlug := extractApprovalSlug(issue.Title)
			resolved := map[string]any{
				"type":        "approval",
				"slug":        approvalSlug,
				"decision":    decision,
				"resolved_at": time.Now().UTC().Format(time.RFC3339),
			}
			b, _ := json.Marshal(resolved)
			fname := filepath.Join(resolvedDir, "approval-"+approvalSlug+".json")
			if _, err := os.Stat(fname); !os.IsNotExist(err) {
				return // already written
			}
			_ = os.WriteFile(fname, b, 0644)
			_ = gc.CloseIssue(ctx, slug, issue.ID)
		}
	}
}

func extractApprovalSlug(title string) string {
	// "[company][APPROVAL:slug] title" → "slug"
	// "[company][approval] deploy to staging?" → "deploy-to-staging" (old format)
	if idx := strings.Index(title, "[APPROVAL:"); idx != -1 {
		rest := title[idx+len("[APPROVAL:"):]
		if end := strings.Index(rest, "]"); end != -1 {
			return rest[:end]
		}
	}
	parts := strings.SplitN(title, "] ", 3)
	if len(parts) < 3 {
		return "unknown"
	}
	s := strings.ToLower(strings.TrimSpace(parts[2]))
	s = strings.ReplaceAll(s, " ", "-")
	return s
}
