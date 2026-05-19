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

		// Check unprocessed first, then already-processed location.
		candidates := []string{
			filepath.Join(workspaceDir, ".needs", "pre-mvp-assessment.json"),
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

	// Pull env vars from the Coolify deployment back into the local .env so a fresh
	// workspace (e.g. after a container redeploy wiped the volume) recovers them.
	RestoreEnvFromCoolify(task.CompanySlug, envFile, s.db, s.cfg.CoolifyURL, s.cfg.CoolifyToken)

	// Sync whatever is currently in .env to Coolify so the live app is up-to-date
	// before the agent runs. triggerRedeploy=true so the container picks up the vars.
	SyncEnvToCoolify(task.CompanySlug, envFile, s.db, s.cfg.CoolifyURL, s.cfg.CoolifyToken, true)

	// 2. Read IDEA.md — local first, fall back to Gitea API if missing from clone
	ideaPath := filepath.Join(workspaceDir, "IDEA.md")
	ideaBytes, err := os.ReadFile(ideaPath)
	if err != nil {
		if !os.IsNotExist(err) {
			return fmt.Errorf("read IDEA.md: %w", err)
		}
		log.Printf("[supervisor] IDEA.md not in clone for %s, fetching from Gitea", task.CompanySlug)
		content, fetchErr := s.gc.ReadFile(ctx, task.CompanySlug, "IDEA.md")
		if fetchErr != nil {
			return fmt.Errorf("IDEA.md missing from repo and Gitea API (%s): %w", task.RepoURL, fetchErr)
		}
		if writeErr := os.WriteFile(ideaPath, []byte(content), 0644); writeErr != nil {
			return fmt.Errorf("write IDEA.md locally: %w", writeErr)
		}
		ideaBytes = []byte(content)
	}
	ideaContent := string(ideaBytes)

	// 3. Generate plan
	plan, err := generatePlan(ctx, ideaContent, workspaceDir, task.CompanySlug, s.cfg.AnthropicAPIKey)
	if err != nil {
		return fmt.Errorf("generate plan: %w", err)
	}
	planBytes, _ := json.Marshal(plan)
	_ = s.db.UpdateBuildTaskPlan(task.ID, models.JSONB(planBytes))

	// 4+5. Spawn agent + monitor concurrently
	agentCtx, agentCancel := context.WithTimeout(ctx, s.cfg.AgentTimeout)
	defer agentCancel()

	monitorCtx, monitorCancel := context.WithCancel(agentCtx)
	defer monitorCancel()

	go watchNeeds(monitorCtx, workspaceDir, task.CompanySlug, s.gc)
	go pollIssues(monitorCtx, workspaceDir, task.CompanySlug, s.gc, s.db, s.cfg.CoolifyURL, s.cfg.CoolifyToken)

	result, err := spawnAgent(agentCtx, workspaceDir, s.cfg)
	monitorCancel()

	if err != nil {
		return fmt.Errorf("agent error: %w", err)
	}
	if result.ExitCode != 0 {
		return fmt.Errorf("agent exited with code %d", result.ExitCode)
	}

	// 6. Final commit and push
	if err := commitAndPush(ctx, workspaceDir, "MVP complete"); err != nil {
		log.Printf("[supervisor] final push warning (may be clean): %v", err)
	}

	// Sync final .env state to Coolify. No redeploy here — the deploy task
	// queued by queueDeploy will do the full TriggerDeploy with the updated vars.
	SyncEnvToCoolify(task.CompanySlug, envFile, s.db, s.cfg.CoolifyURL, s.cfg.CoolifyToken, false)

	return nil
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
