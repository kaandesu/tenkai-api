package supervisor

import (
	"context"
	"encoding/json"
	"fmt"
	gh "founders-toolkit-api/internal/github"
	"founders-toolkit-api/models"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/google/uuid"
)

// authedOriginURL returns the project's origin URL, injecting a fresh GitHub App
// installation token for private repos so git fetch/merge can reach them.
// Falls back to the raw URL when the App isn't configured or the repo is public.
func (s *Supervisor) authedOriginURL(ctx context.Context, project models.Project) string {
	if project.GithubInstallationID == 0 {
		return project.OriginURL
	}
	client := gh.Shared()
	if !client.Configured() {
		log.Printf("[supervisor] %s: private repo but GitHub App not configured", project.Slug)
		return project.OriginURL
	}
	token, _, err := client.InstallationToken(ctx, project.GithubInstallationID)
	if err != nil {
		log.Printf("[supervisor] %s: installation token failed: %v", project.Slug, err)
		return project.OriginURL
	}
	return gh.AuthedCloneURL(project.OriginURL, token)
}

// initTxt is the entrypoint prompt the agent reads on startup (same convention as Kampai).
const projectInitTxt = `Read ./AGENTS.md and execute it fully. Do not explain steps. Execute immediately with no commentary between actions.`

// projectPlaybook is the Tenkai dockerize playbook. The agent makes the user's
// existing app deployable WITHOUT rewriting its business logic.
const projectPlaybook = "" +
	"# Tenkai Deploy Agent\n\n" +
	"You are deploying an existing application that the user imported. Your ONLY job is to make it build and boot on our Coolify infrastructure. You MUST NOT rewrite the app's business logic, rename things, or delete user code. You may ADD deployment files and make conservative, minimal fixes needed to build/boot.\n\n" +
	"## Hard constraints (Coolify expects these exactly)\n" +
	"- Write a root `docker-compose.yml` whose primary web service is named `app`.\n" +
	"- The `app` service MUST listen on port 3000 inside the container (set PORT=3000 / map accordingly). Expose 3000.\n" +
	"- Write a `Dockerfile` that the compose `app` service builds from.\n" +
	"- Add a healthcheck to the `app` service that hits the app's real health path (or `/`).\n\n" +
	"## Steps (update .plan/progress.json after EACH milestone)\n" +
	"1. **detect**: Inspect the repo (package.json, go.mod, requirements.txt, Gemfile, etc.). Determine language, framework, package manager, build & start commands, and any backing services. Write `.tenkai/stack.json` (e.g. {\"language\":\"node\",\"framework\":\"next\",\"package_manager\":\"pnpm\",\"start\":\"pnpm start\",\"services\":[\"postgres\"]}).\n" +
	"2. **dockerfile**: Generate a correct, production `Dockerfile` for the detected stack. Use multi-stage where sensible. App listens on 3000.\n" +
	"3. **compose**: Generate root `docker-compose.yml` with the `app` service.\n" +
	"   - Use `expose: [\"3000\"]` — do NOT use `ports:` mapping. Traefik handles external routing; `ports:` bypasses Traefik and breaks TLS.\n" +
	"   - For pure static sites (only HTML/CSS/JS files, no server code): use `FROM alpine:3.20`, `RUN apk add --no-cache busybox-extras`, `CMD [\"httpd\", \"-f\", \"-p\", \"3000\", \"-h\", \"/www\"]` in the Dockerfile.\n" +
	"   - Do NOT add database containers — managed add-ons are provisioned separately and injected as env vars.\n" +
	"4. **env**: Scan the code for required environment variables (anything read from process.env / os.Getenv / os.environ that has no safe default and is needed to boot). Write `.env.example` documenting each, AND write `.tenkai/required-env.json` as a JSON array of the required variable NAMES only, e.g. [\"DATABASE_URL\",\"STRIPE_SECRET_KEY\"]. Do NOT invent values. Do NOT commit real secrets.\n" +
	"5. **boot-check**: Sanity-check the Dockerfile/compose for obvious build errors and fix conservatively.\n\n" +
	"## Progress protocol\n" +
	"Maintain `.plan/progress.json` shaped like:\n" +
	"{\n  \"current_milestone\": \"compose\",\n  \"milestones\": {\n    \"detect\": {\"status\": \"done\"},\n    \"dockerfile\": {\"status\": \"done\"},\n    \"compose\": {\"status\": \"in_progress\"},\n    \"env\": {\"status\": \"todo\"},\n    \"boot-check\": {\"status\": \"todo\"}\n  },\n  \"blocked_on\": []\n}\n" +
	"Every milestone must end as `done` (or `failed` with an explanation). When you cannot proceed, set the milestone `failed`, add a clear human-readable reason to `blocked_on` (what's wrong + what the user must do), and stop.\n\n" +
	"## Commit\n" +
	"Commit your changes with `git add -A && git commit -m \"chore: tenkai deploy scaffolding\"`. Do not push (the supervisor pushes).\n"

// analyticsPlaybook is the PostHog injection playbook. The agent reads the
// detected stack and adds the minimal PostHog snippet without touching app logic.
const analyticsPlaybook = "" +
	"# Tenkai Analytics Agent\n\n" +
	"Your ONLY job is to add PostHog analytics to this app. Do NOT change business logic, rename files, or refactor anything.\n\n" +
	"## Steps\n" +
	"1. **detect**: Read `.tenkai/stack.json`. Note `language` and `framework`.\n" +
	"2. **inject**: Add PostHog tracking based on the stack:\n" +
	"   - Always associate events with the tenant group. Use group type `process.env.NEXT_PUBLIC_POSTHOG_GROUP_TYPE || process.env.POSTHOG_GROUP_TYPE || 'company'`, group key from `NEXT_PUBLIC_POSTHOG_GROUP_KEY`/`POSTHOG_GROUP_KEY`, and group name from `NEXT_PUBLIC_POSTHOG_GROUP_NAME`/`POSTHOG_GROUP_NAME`.\n" +
	"   - **next.js / react (app router)**: `npm install posthog-js`, create `app/providers.tsx` with `PostHogProvider`, wrap the root layout. Use `process.env.NEXT_PUBLIC_POSTHOG_TOKEN` and host `process.env.NEXT_PUBLIC_POSTHOG_HOST || 'https://eu.i.posthog.com'`. After init, call `posthog.group(groupType, groupKey, { name: groupName })` when `groupKey` is present so all subsequent browser events are linked to the group. Also add the PostHog vars to `.env.example`.\n" +
	"   - **next.js (pages router)**: Same install, wrap `_app.tsx`.\n" +
	"   - **nuxt / vue**: `npm install @posthog/nuxt`, add `'@posthog/nuxt'` to `nuxt.config.ts` modules, set `posthog: { publicKey: process.env.NUXT_PUBLIC_POSTHOG_TOKEN, host: process.env.NUXT_PUBLIC_POSTHOG_HOST || 'https://eu.i.posthog.com' }`. Add a small client plugin that calls `posthog.group(groupType, groupKey, { name: groupName })` when `groupKey` is present.\n" +
	"   - **node / express / fastify**: `npm install posthog-node`, init `const ph = new PostHog(process.env.POSTHOG_TOKEN, { host: process.env.POSTHOG_HOST || 'https://eu.i.posthog.com' })` in the main entry, capture a `server_start` event with `groups: { [groupType]: groupKey }` when `groupKey` is present, and use the same groups object for any added server captures.\n" +
	"   - **python (django / flask / fastapi)**: `pip install posthog`, add `posthog` to `requirements.txt`, init `posthog.project_api_key = os.getenv('POSTHOG_TOKEN')` in settings/main. For captures, pass `groups={group_type: group_key}` when `POSTHOG_GROUP_KEY` is present.\n" +
	"   - **plain HTML / static**: Add the PostHog JS snippet to `index.html` `<head>`, using `window.POSTHOG_TOKEN`/`window.POSTHOG_GROUP_KEY` variables if available. After init, call `posthog.group(groupType, groupKey, { name: groupName })` when `groupKey` is present.\n" +
	"   - **anything else**: Add a best-effort snippet appropriate for the language. Document what you did in a brief comment.\n" +
	"3. **env-example**: Ensure `.env.example` documents `POSTHOG_TOKEN`, `POSTHOG_HOST`, `POSTHOG_GROUP_TYPE`, `POSTHOG_GROUP_KEY`, `POSTHOG_GROUP_NAME`, plus `NEXT_PUBLIC_`/`NUXT_PUBLIC_` equivalents when relevant. Do NOT hardcode real tokens or group keys.\n" +
	"4. **progress**: Update `.plan/progress.json` with milestones `detect`, `inject`, `env-example`.\n\n" +
	"## Commit\n" +
	"When done: `git add -A && git commit -m \"feat: add posthog analytics\"`. Do not push.\n"

// writeAnalyticsPlaybook writes the PostHog injection entrypoint + playbook into the workspace.
func writeAnalyticsPlaybook(workspaceDir string) error {
	if err := os.WriteFile(filepath.Join(workspaceDir, "init.txt"), []byte(projectInitTxt), 0644); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(workspaceDir, ".plan"), 0755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(workspaceDir, "AGENTS.md"), []byte(analyticsPlaybook), 0644)
}

// writeProjectPlaybook writes the agent entrypoint + playbook into the workspace.
func writeProjectPlaybook(workspaceDir string) error {
	if err := os.WriteFile(filepath.Join(workspaceDir, "init.txt"), []byte(projectInitTxt), 0644); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(workspaceDir, ".plan"), 0755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(workspaceDir, "AGENTS.md"), []byte(projectPlaybook), 0644)
}

// runInjectAnalytics clones/pulls the workspace, writes the analytics playbook,
// runs the agent to inject PostHog, then pushes and queues a Coolify deploy.
func (s *Supervisor) runInjectAnalytics(ctx context.Context, task *models.BuildTask) error {
	if task.ProjectID == nil {
		return fmt.Errorf("runInjectAnalytics called without project id")
	}
	project, err := s.db.GetProjectByID(*task.ProjectID)
	if err != nil {
		return fmt.Errorf("load project %d: %w", *task.ProjectID, err)
	}

	workspaceDir := filepath.Join(s.cfg.WorkspaceDir, task.CompanySlug)
	if err := os.MkdirAll(s.cfg.WorkspaceDir, 0755); err != nil {
		return fmt.Errorf("create workspace root: %w", err)
	}

	repoURL := repoURLWithToken(task.RepoURL, s.cfg.GiteaToken)
	if err := cloneOrPull(ctx, repoURL, workspaceDir); err != nil {
		return fmt.Errorf("git sync: %w", err)
	}

	if err := writeAnalyticsPlaybook(workspaceDir); err != nil {
		return fmt.Errorf("write analytics playbook: %w", err)
	}

	agentCtx, agentCancel := context.WithTimeout(ctx, s.cfg.AgentTimeout)
	defer agentCancel()

	const maxRespawns = 1
	for attempt := 0; attempt <= maxRespawns; attempt++ {
		monitorCtx, monitorCancel := context.WithCancel(agentCtx)
		go watchProgress(monitorCtx, workspaceDir, task.ID, s.db)

		result, err := spawnAgent(agentCtx, workspaceDir, s.cfg)
		monitorCancel()
		if err != nil {
			return fmt.Errorf("agent error: %w", err)
		}
		if result.ExitCode != 0 {
			return fmt.Errorf("agent exited with code %d", result.ExitCode)
		}
		if milestonesAllDone(workspaceDir) {
			break
		}
		if attempt < maxRespawns {
			log.Printf("[supervisor] analytics inject incomplete (attempt %d/%d), re-spawning", attempt+1, maxRespawns)
		}
	}

	if err := commitAndPush(ctx, workspaceDir, "feat: add posthog analytics"); err != nil {
		log.Printf("[supervisor] analytics inject push warning: %v", err)
	}

	s.queueProjectDeploy(task, project.ID)
	return nil
}

// runAnalyze runs the dockerize playbook against a project's Gitea repo.
func (s *Supervisor) runAnalyze(ctx context.Context, task *models.BuildTask) error {
	if task.ProjectID == nil {
		return fmt.Errorf("runAnalyze called without project id")
	}
	project, err := s.db.GetProjectByID(*task.ProjectID)
	if err != nil {
		return fmt.Errorf("load project %d: %w", *task.ProjectID, err)
	}

	workspaceDir := filepath.Join(s.cfg.WorkspaceDir, task.CompanySlug)
	if err := os.MkdirAll(s.cfg.WorkspaceDir, 0755); err != nil {
		return fmt.Errorf("create workspace root: %w", err)
	}

	// Clone/pull our Gitea mirror.
	repoURL := repoURLWithToken(task.RepoURL, s.cfg.GiteaToken)
	if err := cloneOrPull(ctx, repoURL, workspaceDir); err != nil {
		return fmt.Errorf("git sync: %w", err)
	}

	// Resync: pull the latest code from the user's origin, preserving our
	// scaffolding commits on top (best-effort; conflicts surface as blockers).
	if project.OriginURL != "" {
		mergeOriginIntoWorkspace(ctx, workspaceDir, s.authedOriginURL(ctx, project), project.DefaultBranch)
	}

	// Deterministic fast path: check what files exist before spinning up the agent.
	profile := scanRepoProfile(workspaceDir)

	switch {
	case profile.hasDockerfile && profile.hasCompose:
		// Repo already has Docker setup — validate/fix with OpenAI, skip agent.
		log.Printf("[supervisor] analyze %s: found Dockerfile+compose, using OpenAI validation path", task.CompanySlug)
		if err := validateAndFixWithOpenAI(ctx, workspaceDir); err != nil {
			log.Printf("[supervisor] analyze %s: OpenAI validation failed, falling back to agent: %v", task.CompanySlug, err)
			goto runAgent
		}

	case profile.isStaticOnly:
		// Pure static HTML — write a tiny alpine+httpd scaffold.
		log.Printf("[supervisor] analyze %s: pure static site detected, writing static scaffold", task.CompanySlug)
		if err := writeStaticSiteScaffold(workspaceDir); err != nil {
			log.Printf("[supervisor] analyze %s: static scaffold write failed, falling back to agent: %v", task.CompanySlug, err)
			goto runAgent
		}

	default:
		goto runAgent
	}

	// Fast-path post-processing (skips agent).
	syncRequiredEnvs(workspaceDir, project.ID, s.db)
	if stack := readStackJSON(workspaceDir); len(stack) > 0 {
		project.Stack = models.JSONB(stack)
		_ = s.db.UpdateProject(&project)
	}
	if err := commitAndPush(ctx, workspaceDir, "chore: tenkai deploy scaffolding"); err != nil {
		log.Printf("[supervisor] analyze push warning (may be clean): %v", err)
	}
	if originHead, err := remoteHeadCommit(ctx, workspaceDir, "vc_origin", project.DefaultBranch); err == nil && originHead != "" {
		project.LastScaffoldCommit = originHead
		_ = s.db.UpdateProject(&project)
	}
	s.queueProjectDeploy(task, project.ID)
	return nil

runAgent:
	// Write the dockerize playbook into the workspace.
	if err := writeProjectPlaybook(workspaceDir); err != nil {
		return fmt.Errorf("write playbook: %w", err)
	}

	// Spawn the agent, re-spawning if it exits with incomplete milestones.
	agentCtx, agentCancel := context.WithTimeout(ctx, s.cfg.AgentTimeout)
	defer agentCancel()

	const maxRespawns = 2
	for attempt := 0; attempt <= maxRespawns; attempt++ {
		monitorCtx, monitorCancel := context.WithCancel(agentCtx)
		go watchProgress(monitorCtx, workspaceDir, task.ID, s.db)

		result, err := spawnAgent(agentCtx, workspaceDir, s.cfg)
		monitorCancel()
		if err != nil {
			return fmt.Errorf("agent error: %w", err)
		}
		if result.ExitCode != 0 {
			return fmt.Errorf("agent exited with code %d", result.ExitCode)
		}
		if milestonesAllDone(workspaceDir) {
			break
		}
		if attempt < maxRespawns {
			log.Printf("[supervisor] analyze incomplete (attempt %d/%d), re-spawning", attempt+1, maxRespawns)
		}
	}

	// Record the env vars the agent discovered as required.
	syncRequiredEnvs(workspaceDir, project.ID, s.db)

	// Record detected stack on the project.
	if stack := readStackJSON(workspaceDir); len(stack) > 0 {
		project.Stack = models.JSONB(stack)
		_ = s.db.UpdateProject(&project)
	}

	// Push the scaffolding to our Gitea mirror.
	if err := commitAndPush(ctx, workspaceDir, "chore: tenkai deploy scaffolding"); err != nil {
		log.Printf("[supervisor] analyze push warning (may be clean): %v", err)
	}

	// Record the origin commit that was just scaffolded so future resyncs can
	// skip the agent when only non-scaffold files change.
	if originHead, err := remoteHeadCommit(ctx, workspaceDir, "vc_origin", project.DefaultBranch); err == nil && originHead != "" {
		project.LastScaffoldCommit = originHead
		_ = s.db.UpdateProject(&project)
	}

	// Queue the deploy.
	s.queueProjectDeploy(task, project.ID)
	return nil
}

// runAutoSync is the push-triggered, agentless sync path. It pulls the latest
// origin, merges it on top of our scaffolding, pushes to Gitea, and redeploys —
// never running the agent. On any fetch/merge error it logs and stops (it does
// NOT fall back to runAnalyze), keeping auto-sync free and predictable.
func (s *Supervisor) runAutoSync(ctx context.Context, task *models.BuildTask) error {
	if task.ProjectID == nil {
		return fmt.Errorf("runAutoSync called without project id")
	}
	project, err := s.db.GetProjectByID(*task.ProjectID)
	if err != nil {
		return fmt.Errorf("load project %d: %w", *task.ProjectID, err)
	}

	workspaceDir := filepath.Join(s.cfg.WorkspaceDir, task.CompanySlug)
	if err := os.MkdirAll(s.cfg.WorkspaceDir, 0755); err != nil {
		return fmt.Errorf("create workspace root: %w", err)
	}

	// Sync our Gitea mirror copy.
	repoURL := repoURLWithToken(task.RepoURL, s.cfg.GiteaToken)
	if err := cloneOrPull(ctx, repoURL, workspaceDir); err != nil {
		return fmt.Errorf("git sync: %w", err)
	}

	// No origin (e.g. marketplace template) — just redeploy current HEAD.
	if project.OriginURL == "" {
		s.queueProjectDeploy(task, project.ID)
		return nil
	}

	branch := project.DefaultBranch
	if branch == "" {
		branch = "main"
	}
	originURL := s.authedOriginURL(ctx, project)

	if err := fetchOrigin(ctx, workspaceDir, originURL, branch); err != nil {
		log.Printf("[supervisor] autosync %s: fetch failed, skipping: %v", task.CompanySlug, err)
		return nil
	}
	latestOriginCommit, err := remoteHeadCommit(ctx, workspaceDir, "vc_origin", branch)
	if err != nil {
		log.Printf("[supervisor] autosync %s: cannot read origin HEAD, skipping: %v", task.CompanySlug, err)
		return nil
	}

	if err := mergeOrigin(ctx, workspaceDir, originURL, branch); err != nil {
		log.Printf("[supervisor] autosync %s: merge failed, skipping (use manual resync): %v", task.CompanySlug, err)
		return nil
	}

	if err := commitAndPush(ctx, workspaceDir, "chore: auto-sync pull"); err != nil {
		log.Printf("[supervisor] autosync %s: push warning: %v", task.CompanySlug, err)
	}

	// Track the new origin HEAD so a later manual resync diffs from here.
	project.LastScaffoldCommit = latestOriginCommit
	_ = s.db.UpdateProject(&project)

	s.queueProjectDeploy(task, project.ID)
	return nil
}

// runResync is the smart resync path: pull the latest origin, diff against the
// last scaffolded commit, and only spin up the agent if scaffold-relevant files
// changed. If the merge itself fails, fall back to a full agent analyze.
func (s *Supervisor) runResync(ctx context.Context, task *models.BuildTask) error {
	if task.ProjectID == nil {
		return fmt.Errorf("runResync called without project id")
	}
	project, err := s.db.GetProjectByID(*task.ProjectID)
	if err != nil {
		return fmt.Errorf("load project %d: %w", *task.ProjectID, err)
	}

	workspaceDir := filepath.Join(s.cfg.WorkspaceDir, task.CompanySlug)
	if err := os.MkdirAll(s.cfg.WorkspaceDir, 0755); err != nil {
		return fmt.Errorf("create workspace root: %w", err)
	}

	// 1. Sync our Gitea mirror copy.
	repoURL := repoURLWithToken(task.RepoURL, s.cfg.GiteaToken)
	if err := cloneOrPull(ctx, repoURL, workspaceDir); err != nil {
		return fmt.Errorf("git sync: %w", err)
	}

	// 2. If no origin URL (e.g. marketplace template), just redeploy directly.
	if project.OriginURL == "" {
		log.Printf("[supervisor] resync %s: no origin URL, queuing deploy directly", task.CompanySlug)
		s.queueProjectDeploy(task, project.ID)
		return nil
	}

	branch := project.DefaultBranch
	if branch == "" {
		branch = "main"
	}
	originURL := s.authedOriginURL(ctx, project)

	// 3. Fetch origin so we can inspect what changed before merging.
	if err := fetchOrigin(ctx, workspaceDir, originURL, branch); err != nil {
		// Can't reach origin — fall back to agent so it can surface the error.
		log.Printf("[supervisor] resync %s: fetch failed, falling back to full analyze: %v", task.CompanySlug, err)
		return s.runAnalyze(ctx, task)
	}

	latestOriginCommit, err := remoteHeadCommit(ctx, workspaceDir, "vc_origin", branch)
	if err != nil {
		log.Printf("[supervisor] resync %s: cannot read origin HEAD, falling back: %v", task.CompanySlug, err)
		return s.runAnalyze(ctx, task)
	}

	// 4. Decide whether the agent needs to run.
	needsAgent := false
	if project.LastScaffoldCommit == "" {
		// Never scaffolded deterministically — run the agent.
		log.Printf("[supervisor] resync %s: no scaffold baseline, running agent", task.CompanySlug)
		needsAgent = true
	} else if latestOriginCommit == project.LastScaffoldCommit {
		// Origin hasn't changed at all.
		log.Printf("[supervisor] resync %s: origin unchanged (%s), redeploy only", task.CompanySlug, latestOriginCommit[:8])
	} else {
		changed, diffErr := scaffoldFilesChangedSince(ctx, workspaceDir, project.LastScaffoldCommit, "vc_origin/"+branch)
		if diffErr != nil {
			log.Printf("[supervisor] resync %s: diff error, running agent: %v", task.CompanySlug, diffErr)
			needsAgent = true
		} else if changed {
			log.Printf("[supervisor] resync %s: scaffold-relevant files changed, running agent", task.CompanySlug)
			needsAgent = true
		} else {
			log.Printf("[supervisor] resync %s: only non-scaffold files changed, skipping agent", task.CompanySlug)
		}
	}

	if needsAgent {
		// Merge happens inside runAnalyze via mergeOriginIntoWorkspace.
		// Re-use the existing analyze path which also records the new scaffold commit.
		return s.runAnalyze(ctx, task)
	}

	// 5. Agentless path: merge origin + push + deploy.
	if err := mergeOrigin(ctx, workspaceDir, originURL, branch); err != nil {
		// Auto-merge failed (unexpected for -X theirs) — let the agent sort it out.
		log.Printf("[supervisor] resync %s: merge failed, falling back to agent: %v", task.CompanySlug, err)
		return s.runAnalyze(ctx, task)
	}

	if err := commitAndPush(ctx, workspaceDir, "chore: resync pull"); err != nil {
		log.Printf("[supervisor] resync %s: push warning: %v", task.CompanySlug, err)
	}

	// Update the scaffold baseline to the new origin HEAD.
	project.LastScaffoldCommit = latestOriginCommit
	_ = s.db.UpdateProject(&project)

	s.queueProjectDeploy(task, project.ID)
	return nil
}

// fetchOrigin adds vc_origin and fetches it without merging.
func fetchOrigin(ctx context.Context, dir, originURL, branch string) error {
	run := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		cmd.Env = gitEnv()
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	run("remote", "remove", "vc_origin")
	if _, err := run("remote", "add", "vc_origin", originURL); err != nil {
		return fmt.Errorf("remote add: %w", err)
	}
	if out, err := run("fetch", "vc_origin", branch); err != nil {
		return fmt.Errorf("fetch: %w\n%s", err, out)
	}
	return nil
}

// syncRequiredEnvs reads .tenkai/required-env.json and marks each key required.
func syncRequiredEnvs(workspaceDir string, projectID int64, db interface {
	MarkProjectEnvRequired(projectID int64, key string) error
}) {
	data, err := os.ReadFile(filepath.Join(workspaceDir, ".tenkai", "required-env.json"))
	if err != nil {
		return
	}
	var keys []string
	if err := json.Unmarshal(data, &keys); err != nil {
		log.Printf("[supervisor] parse required-env.json: %v", err)
		return
	}
	for _, k := range keys {
		if k == "" {
			continue
		}
		if err := db.MarkProjectEnvRequired(projectID, k); err != nil {
			log.Printf("[supervisor] mark required env %s: %v", k, err)
		}
	}
}

func readStackJSON(workspaceDir string) []byte {
	data, err := os.ReadFile(filepath.Join(workspaceDir, ".tenkai", "stack.json"))
	if err != nil || !json.Valid(data) {
		return nil
	}
	return data
}

func (s *Supervisor) queueProjectDeploy(task *models.BuildTask, projectID int64) {
	active, err := s.db.HasActiveDeployTask(task.CompanySlug)
	if err != nil {
		log.Printf("[supervisor] queueProjectDeploy active check error: %v", err)
		return
	}
	if active {
		return
	}
	pid := projectID
	dt := &models.DeployTask{
		ID:          uuid.New().String(),
		CompanyID:   0,
		CompanySlug: task.CompanySlug,
		ProjectID:   &pid,
		Status:      "queued",
		MaxRetries:  3,
	}
	if err := s.db.CreateDeployTask(dt); err != nil {
		log.Printf("[supervisor] queueProjectDeploy create error: %v", err)
		return
	}
	_ = time.Now()
}
