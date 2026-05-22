package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"founders-toolkit-api/internal/crypto"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/gitea"
	"founders-toolkit-api/models"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type needsEnv struct {
	Type        string `json:"type"`
	Key         string `json:"key"`
	Reason      string `json:"reason"`      // legacy field
	Description string `json:"description"` // preferred field
	Service     string `json:"service"`     // legacy field
	Milestone   string `json:"milestone"`   // preferred field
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
		envBody := fmt.Sprintf("**Key:** `%s`\n\n%s", ev.Key, ev.Description)
		if milestone != "" {
			envBody += fmt.Sprintf("\n\n*Required by: %s*", milestone)
		}
		if setupSteps != "" {
			envBody += fmt.Sprintf("\n\n**Setup:** %s", setupSteps)
		}
		if _, err := gc.CreateIssue(ctx, slug, gitea.IssueCreate{
			Title:  title,
			Body:   envBody,
			Labels: requestedLabels,
		}); err != nil {
			log.Printf("[monitor] create ENV issue %s: %v", ev.Key, err)
		}
	}

	// Approval issues are NOT created from the assessment — the agent pitches
	// big decisions individually via .needs/approval-*.json (section 17 of AGENTS.md).
	_ = pendingLabels
	return nil
}

func issueExistsForKey(issues []gitea.Issue, issueType, key string) bool {
	needle := "[" + issueType + ":" + key + "]"
	legacyNeedle := "[" + strings.ToLower(issueType) + "]"
	for _, issue := range issues {
		if strings.Contains(issue.Title, needle) {
			return true
		}
		// Catch legacy format: [env] KEY or [approval] title — key appears verbatim in title
		if strings.Contains(issue.Title, legacyNeedle) && strings.Contains(issue.Title, key) {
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
		existing, _ := gc.ListIssues(ctx, slug, "all")
		if issueExistsForKey(existing, "ENV", req.Key) {
			return nil
		}
		desc := req.Description
		if desc == "" {
			desc = req.Reason
		}
		milestone := req.Milestone
		if milestone == "" {
			milestone = req.Service
		}
		var title string
		if milestone != "" {
			title = fmt.Sprintf("[%s][ENV:%s][%s] %s", slug, req.Key, milestone, desc)
		} else {
			title = fmt.Sprintf("[%s][ENV:%s] %s", slug, req.Key, desc)
		}
		body := fmt.Sprintf("**Key:** `%s`\n\n%s", req.Key, desc)
		if milestone != "" {
			body += fmt.Sprintf("\n\n*Required by: %s*", milestone)
		}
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
		existing, _ := gc.ListIssues(ctx, slug, "all")
		if issueExistsForKey(existing, "APPROVAL", req.Slug) {
			return nil
		}
		title := fmt.Sprintf("[%s][APPROVAL:%s] %s", slug, req.Slug, req.Title)
		body := req.Reason
		if body == "" {
			body = req.Title
		}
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
func pollIssues(ctx context.Context, workspaceDir, companySlug string, gc *gitea.Client, db *database.Service, coolifyURL, coolifyToken string) {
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
				handleIssueUpdate(ctx, issue, workspaceDir, envFile, resolvedDir, companySlug, gc, db, coolifyURL, coolifyToken)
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

func handleIssueUpdate(ctx context.Context, issue gitea.Issue, workspaceDir, envFile, resolvedDir, slug string, gc *gitea.Client, db *database.Service, coolifyURL, coolifyToken string) {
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

		if db != nil && coolifyURL != "" && coolifyToken != "" {
			if deployment, err := db.GetCompanyDeployment(slug); err == nil {
				if raw, readErr := os.ReadFile(envFile); readErr == nil {
					envs := parseEnvContent(string(raw))
					if setErr := coolifyBulkSetEnvVars(coolifyURL, coolifyToken, deployment.CoolifyAppUUID, envs); setErr != nil {
						log.Printf("[monitor] coolify env update failed for %s: %v", slug, setErr)
					} else if _, trigErr := coolifyTriggerDeploy(coolifyURL, coolifyToken, deployment.CoolifyAppUUID); trigErr != nil {
						log.Printf("[monitor] coolify redeploy failed for %s: %v", slug, trigErr)
					} else {
						log.Printf("[monitor] coolify env updated and redeploy triggered for %s", slug)
					}
				}
			}
		}

		return
	}

	if isApproval {
		if hasLabel(issue, "approved") || hasLabel(issue, "rejected") {
			decision := "approved"
			if hasLabel(issue, "rejected") {
				decision = "rejected"
			}
			approvalSlug := extractApprovalSlug(issue.Title)
			var note string
			if comments, err := gc.GetIssueComments(ctx, slug, issue.ID); err == nil && len(comments) > 0 {
				var p struct {
					Note string `json:"note"`
				}
				_ = json.Unmarshal([]byte(comments[len(comments)-1].Body), &p)
				note = p.Note
			}
			resolved := map[string]any{
				"type":        "approval",
				"slug":        approvalSlug,
				"decision":    decision,
				"note":        note,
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

// watchProgress polls the agent's .plan/progress.json every 10 seconds and syncs
// it into the build_tasks.progress column so the status API reflects live state.
func watchProgress(ctx context.Context, workspaceDir, taskID string, db *database.Service) {
	progressFile := filepath.Join(workspaceDir, ".plan", "progress.json")
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			raw, err := os.ReadFile(progressFile)
			if err != nil {
				continue
			}
			_ = db.UpdateBuildTaskProgress(taskID, models.JSONB(raw))
		}
	}
}

// SyncEnvToCoolify reads the workspace .env and pushes all vars to the Coolify
// deployment for the given slug. If triggerRedeploy is true it also starts a new
// deployment so the running container picks up the changes immediately.
// Silently skips when there is no deployment record yet or the .env is absent.
func SyncEnvToCoolify(slug, envFile string, db *database.Service, coolifyURL, coolifyToken string, triggerRedeploy bool) {
	if db == nil || coolifyURL == "" || coolifyToken == "" {
		return
	}
	deployment, err := db.GetCompanyDeployment(slug)
	if err != nil {
		return // not deployed yet
	}
	raw, err := os.ReadFile(envFile)
	if err != nil || len(raw) == 0 {
		return
	}
	envs := parseEnvContent(string(raw))
	if len(envs) == 0 {
		return
	}
	if err := coolifyBulkSetEnvVars(coolifyURL, coolifyToken, deployment.CoolifyAppUUID, envs); err != nil {
		log.Printf("[supervisor] coolify env sync failed for %s: %v", slug, err)
		return
	}
	if triggerRedeploy {
		if _, err := coolifyTriggerDeploy(coolifyURL, coolifyToken, deployment.CoolifyAppUUID); err != nil {
			log.Printf("[supervisor] coolify redeploy after env sync failed for %s: %v", slug, err)
		} else {
			log.Printf("[supervisor] coolify env synced and redeployed for %s", slug)
		}
	} else {
		log.Printf("[supervisor] coolify env synced for %s", slug)
	}
}

// RestoreEnvFromCoolify fetches the env vars stored in the Coolify deployment and
// merges them into the local .env file. Existing keys in .env are NOT overwritten
// — local wins. This is called right after cloneOrPull so a fresh workspace
// recovers any vars that weren't committed to the repo.
func RestoreEnvFromCoolify(slug, envFile string, db *database.Service, coolifyURL, coolifyToken string) {
	if db == nil || coolifyURL == "" || coolifyToken == "" {
		return
	}
	deployment, err := db.GetCompanyDeployment(slug)
	if err != nil {
		return
	}
	remote, err := coolifyGetEnvVars(coolifyURL, coolifyToken, deployment.CoolifyAppUUID)
	if err != nil {
		log.Printf("[supervisor] coolify env restore failed for %s: %v", slug, err)
		return
	}
	if len(remote) == 0 {
		return
	}

	// Read whatever is already on disk so we don't overwrite local values.
	existing := map[string]bool{}
	if raw, readErr := os.ReadFile(envFile); readErr == nil {
		for k := range parseEnvContent(string(raw)) {
			existing[k] = true
		}
	}

	wrote := 0
	for k, v := range remote {
		if existing[k] {
			continue
		}
		if err := writeEnvVar(envFile, k, v); err != nil {
			log.Printf("[supervisor] write restored env %s for %s: %v", k, slug, err)
		} else {
			wrote++
		}
	}
	if wrote > 0 {
		log.Printf("[supervisor] restored %d env var(s) from coolify for %s", wrote, slug)
	}
}

func coolifyGetEnvVars(baseURL, token, appUUID string) (map[string]string, error) {
	req, err := http.NewRequest(http.MethodGet,
		strings.TrimRight(baseURL, "/")+"/api/v1/applications/"+appUUID+"/envs", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d: %s", resp.StatusCode, string(body))
	}
	var entries []struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	if err := json.Unmarshal(body, &entries); err != nil {
		return nil, fmt.Errorf("decode envs: %w", err)
	}
	result := make(map[string]string, len(entries))
	for _, e := range entries {
		if e.Key != "" {
			result[e.Key] = e.Value
		}
	}
	return result, nil
}

func parseEnvContent(content string) map[string]string {
	envs := map[string]string{}
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		idx := strings.IndexByte(line, '=')
		if idx < 1 {
			continue
		}
		envs[line[:idx]] = line[idx+1:]
	}
	return envs
}

func coolifyBulkSetEnvVars(baseURL, token, appUUID string, envs map[string]string) error {
	type entry struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	type payload struct {
		Data []entry `json:"data"`
	}
	p := payload{}
	for k, v := range envs {
		p.Data = append(p.Data, entry{Key: k, Value: v})
	}
	if len(p.Data) == 0 {
		return nil
	}
	body, _ := json.Marshal(p)
	req, err := http.NewRequest(http.MethodPatch,
		strings.TrimRight(baseURL, "/")+"/api/v1/applications/"+appUUID+"/envs/bulk",
		bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("status %d: %s", resp.StatusCode, string(b))
	}
	return nil
}

func coolifyTriggerDeploy(baseURL, token, appUUID string) (string, error) {
	req, err := http.NewRequest(http.MethodGet,
		strings.TrimRight(baseURL, "/")+"/api/v1/deploy?uuid="+appUUID, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("status %d: %s", resp.StatusCode, string(body))
	}
	var result struct {
		Deployments []struct {
			DeploymentUUID string `json:"deployment_uuid"`
		} `json:"deployments"`
	}
	if err := json.Unmarshal(body, &result); err != nil || len(result.Deployments) == 0 {
		return "", nil
	}
	return result.Deployments[0].DeploymentUUID, nil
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
