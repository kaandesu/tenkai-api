package supervisor

import (
	"context"
	"encoding/json"
	"fmt"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/gitea"
	"founders-toolkit-api/models"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/google/uuid"
)

func newUUID() string { return uuid.New().String() }

type Supervisor struct {
	db  *database.Service
	cfg *Config
	gc  *gitea.Client
}

func New(db *database.Service, cfg *Config) *Supervisor {
	gc := gitea.NewClient(cfg.GiteaURL, cfg.GiteaToken, cfg.GiteaOrg)
	return &Supervisor{db: db, cfg: cfg, gc: gc}
}

// Start blocks until SIGINT/SIGTERM. It checks for the agent CLI, then starts workers.
func (s *Supervisor) Start(ctx context.Context) {
	if err := EnsureAgentInstalled(ctx, s.cfg); err != nil {
		log.Fatalf("[supervisor] %v", err)
	}

	if err := os.MkdirAll(s.cfg.WorkspaceDir, 0755); err != nil {
		log.Fatalf("[supervisor] cannot create workspace dir %s: %v", s.cfg.WorkspaceDir, err)
	}

	ctx, cancel := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	// On startup: ensure Gitea issues exist for any pre-mvp-assessment files found in workspaces.
	s.syncAllAssessments(ctx)

	// Stale task recovery goroutine
	go s.recoverLoop(ctx)

	// Worker goroutines
	for i := 0; i < s.cfg.WorkerCount; i++ {
		workerID := fmt.Sprintf("%s-%d-%d", hostname(), os.Getpid(), i)
		go s.workerLoop(ctx, workerID)
	}

	log.Printf("[supervisor] started %d workers (workspace=%s)", s.cfg.WorkerCount, s.cfg.WorkspaceDir)
	<-ctx.Done()
	log.Printf("[supervisor] shutting down")
}

func hostname() string {
	h, _ := os.Hostname()
	if h == "" {
		h = "unknown"
	}
	return h
}

// syncAllAssessments scans every workspace subdirectory for a pre-mvp-assessment.json
// (in .needs/ or .needs/processing/) and ensures Gitea issues exist for all items.
func (s *Supervisor) syncAllAssessments(ctx context.Context) {
	entries, err := os.ReadDir(s.cfg.WorkspaceDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		slug := entry.Name()
		workspaceDir := filepath.Join(s.cfg.WorkspaceDir, slug)

		// Check both filenames (pre-kickstart-assessment is the current name,
		// pre-mvp-assessment is the legacy name), unprocessed before processed.
		candidates := []string{
			filepath.Join(workspaceDir, ".needs", "pre-kickstart-assessment.json"),
			filepath.Join(workspaceDir, ".needs", "pre-mvp-assessment.json"),
			filepath.Join(workspaceDir, ".needs", "processing", "pre-kickstart-assessment.json"),
			filepath.Join(workspaceDir, ".needs", "processing", "pre-mvp-assessment.json"),
		}
		for _, path := range candidates {
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			var af assessmentFile
			if err := json.Unmarshal(data, &af); err != nil || af.Type != "assessment" {
				continue
			}
			log.Printf("[supervisor] syncing assessment issues for %s", slug)
			if err := syncAssessmentIssues(ctx, af, slug, s.gc); err != nil {
				log.Printf("[supervisor] assessment sync error for %s: %v", slug, err)
			}
			break
		}
	}
}

func (s *Supervisor) recoverLoop(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.db.RecoverStaleBuildTasks(); err != nil {
				log.Printf("[supervisor] stale recovery error: %v", err)
			}
		}
	}
}

func (s *Supervisor) workerLoop(ctx context.Context, workerID string) {
	log.Printf("[worker %s] started", workerID)
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		task, err := s.db.ClaimBuildTask(workerID)
		if err != nil {
			log.Printf("[worker %s] claim error: %v", workerID, err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(s.cfg.PollInterval):
			}
			continue
		}
		if task == nil {
			select {
			case <-ctx.Done():
				return
			case <-time.After(s.cfg.PollInterval):
			}
			continue
		}

		log.Printf("[worker %s] claimed task %s (slug=%s)", workerID, task.ID, task.CompanySlug)
		if err := s.runBuild(ctx, task); err != nil {
			log.Printf("[worker %s] build error for task %s: %v", workerID, task.ID, err)
			if task.RetryCount < task.MaxRetries {
				if resetErr := s.db.ResetBuildTaskToQueued(task.ID); resetErr != nil {
					log.Printf("[worker %s] reset error: %v", workerID, resetErr)
					_ = s.db.MarkBuildTaskFailed(task.ID, err.Error())
				}
			} else {
				_ = s.db.MarkBuildTaskFailed(task.ID, err.Error())
			}
		} else {
			_ = s.db.MarkBuildTaskCompleted(task.ID)
			s.queueDeploy(task)
		}
	}
}

func (s *Supervisor) runBuild(ctx context.Context, task *models.BuildTask) error {
	// VibeCloud projects: route to analyze (full agent) or resync (deterministic first).
	if task.ProjectID != nil {
		switch task.TaskType {
		case "resync":
			return s.runResync(ctx, task)
		case "autosync":
			return s.runAutoSync(ctx, task)
		case "inject_analytics":
			return s.runInjectAnalytics(ctx, task)
		default:
			return s.runAnalyze(ctx, task)
		}
	}

	workspaceDir := filepath.Join(s.cfg.WorkspaceDir, task.CompanySlug)
	envFile := filepath.Join(workspaceDir, ".env")
	// Only create the parent; git clone will create the slug dir itself
	if err := os.MkdirAll(s.cfg.WorkspaceDir, 0755); err != nil {
		return fmt.Errorf("create workspace root: %w", err)
	}

	// 1. Clone or pull repo
	repoURL := repoURLWithToken(task.RepoURL, s.cfg.GiteaToken)
	if err := cloneOrPull(ctx, repoURL, workspaceDir); err != nil {
		return fmt.Errorf("git sync: %w", err)
	}

	// On the first execution of a new build task (RetryCount == 0), clear plan.json and
	// progress.json so the agent re-plans from the current product-plan.json + BUILT_FEATURES.md.
	// On retries (RetryCount > 0) these files are left intact so the agent resumes from where it was.
	// BUILT_FEATURES.md is never cleared — it persists as the feature registry across all builds.
	if task.RetryCount == 0 {
		for _, f := range []string{".plan/plan.json", ".plan/progress.json"} {
			_ = os.Remove(filepath.Join(workspaceDir, f))
		}
	}

	// Pull env vars from the Coolify deployment back into the local .env so a fresh
	// workspace (e.g. after a container redeploy wiped the volume) recovers them.
	RestoreEnvFromCoolify(task.CompanySlug, envFile, s.db, s.cfg.CoolifyURL, s.cfg.CoolifyToken)

	// Sync whatever is currently in .env to Coolify so the live app is up-to-date
	// before the agent runs. triggerRedeploy=true so the container picks up the vars.
	SyncEnvToCoolify(task.CompanySlug, envFile, s.db, s.cfg.CoolifyURL, s.cfg.CoolifyToken, true)

	// 2. Spawn agent — re-spawn up to 3 times if it exits before all milestones are done.
	agentCtx, agentCancel := context.WithTimeout(ctx, s.cfg.AgentTimeout)
	defer agentCancel()

	const maxRespawns = 3
	for attempt := 0; attempt <= maxRespawns; attempt++ {
		monitorCtx, monitorCancel := context.WithCancel(agentCtx)
		go watchNeeds(monitorCtx, workspaceDir, task.CompanySlug, s.gc)
		go pollIssues(monitorCtx, workspaceDir, task.CompanySlug, s.gc, s.db, s.cfg.CoolifyURL, s.cfg.CoolifyToken)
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
			log.Printf("[supervisor] agent exited with incomplete milestones (attempt %d/%d), re-spawning", attempt+1, maxRespawns)
		}
	}

	// Push any uncommitted work the agent left behind (agent commits "MVP complete" itself).
	if err := commitAndPush(ctx, workspaceDir, "chore: post-build sync"); err != nil {
		log.Printf("[supervisor] final push warning (may be clean): %v", err)
	}

	// Sync final .env state to Coolify. No redeploy here — the deploy task
	// queued by queueDeploy will do the full TriggerDeploy with the updated vars.
	SyncEnvToCoolify(task.CompanySlug, envFile, s.db, s.cfg.CoolifyURL, s.cfg.CoolifyToken, false)

	return nil
}

// milestonesAllDone reads .plan/progress.json and returns true when every
// milestone has status "done" or "failed" (or the file doesn't exist yet,
// meaning the agent never wrote it — treat as not done).
func milestonesAllDone(workspaceDir string) bool {
	data, err := os.ReadFile(filepath.Join(workspaceDir, ".plan", "progress.json"))
	if err != nil {
		return false
	}
	var progress struct {
		Milestones map[string]struct {
			Status string `json:"status"`
		} `json:"milestones"`
	}
	if err := json.Unmarshal(data, &progress); err != nil || len(progress.Milestones) == 0 {
		return false
	}
	for _, m := range progress.Milestones {
		if m.Status != "done" && m.Status != "failed" {
			return false
		}
	}
	return true
}

func (s *Supervisor) queueDeploy(task *models.BuildTask) {
	active, err := s.db.HasActiveDeployTask(task.CompanySlug)
	if err != nil {
		log.Printf("[supervisor] queueDeploy: check active error for %s: %v", task.CompanySlug, err)
		return
	}
	if active {
		log.Printf("[supervisor] queueDeploy: deploy already active for %s, skipping", task.CompanySlug)
		return
	}

	deployTask := &models.DeployTask{
		ID:          newUUID(),
		CompanyID:   task.CompanyID,
		CompanySlug: task.CompanySlug,
		Status:      "queued",
		MaxRetries:  3,
	}
	if err := s.db.CreateDeployTask(deployTask); err != nil {
		log.Printf("[supervisor] queueDeploy: failed to queue deploy for %s: %v", task.CompanySlug, err)
		return
	}
	log.Printf("[supervisor] queueDeploy: deploy task %s queued for %s", deployTask.ID, task.CompanySlug)
}
