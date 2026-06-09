package deployer

import (
	"context"
	"fmt"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/email"
	"founders-toolkit-api/models"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"
)

const (
	deployPollInterval = 10 * time.Second
	deployTimeout      = 10 * time.Minute
)

type Deployer struct {
	db      *database.Service
	cfg     *Config
	coolify *CoolifyClient
	mailer  *email.Client
}

func New(db *database.Service, cfg *Config, mailer *email.Client) *Deployer {
	coolify := NewCoolifyClient(cfg.CoolifyURL, cfg.CoolifyToken, cfg.CoolifyProjectUUID, cfg.CoolifyEnvironmentUUID, cfg.CoolifyServerUUID, cfg.CoolifyPrivateKeyUUID).
		WithDBPortRange(cfg.DBPortStart, cfg.DBPortEnd)
	return &Deployer{db: db, cfg: cfg, coolify: coolify, mailer: mailer}
}

func (d *Deployer) Start(ctx context.Context) {
	ctx, cancel := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	d.Preflight()

	go d.recoverLoop(ctx)

	for i := 0; i < d.cfg.WorkerCount; i++ {
		workerID := fmt.Sprintf("%s-%d-%d", hostname(), os.Getpid(), i)
		go d.workerLoop(ctx, workerID)
	}

	log.Printf("[deployer] started %d workers", d.cfg.WorkerCount)
	<-ctx.Done()
	log.Printf("[deployer] shutting down")
}

func hostname() string {
	h, _ := os.Hostname()
	if h == "" {
		h = "unknown"
	}
	return h
}

func (d *Deployer) recoverLoop(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := d.db.RecoverStaleDeployTasks(); err != nil {
				log.Printf("[deployer] stale recovery error: %v", err)
			}
		}
	}
}

func (d *Deployer) workerLoop(ctx context.Context, workerID string) {
	log.Printf("[deploy-worker %s] started", workerID)
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		task, err := d.db.ClaimDeployTask(workerID)
		if err != nil {
			log.Printf("[deploy-worker %s] claim error: %v", workerID, err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(d.cfg.PollInterval):
			}
			continue
		}
		if task == nil {
			select {
			case <-ctx.Done():
				return
			case <-time.After(d.cfg.PollInterval):
			}
			continue
		}

		log.Printf("[deploy-worker %s] claimed task %s (slug=%s)", workerID, task.ID, task.CompanySlug)
		if err := d.runDeploy(ctx, task); err != nil {
			log.Printf("[deploy-worker %s] error for task %s: %v", workerID, task.ID, err)
			if task.RetryCount < task.MaxRetries {
				reset, resetErr := d.db.ResetDeployTaskToQueued(task.ID)
				if resetErr != nil {
					log.Printf("[deploy-worker %s] reset error: %v", workerID, resetErr)
					_ = d.db.MarkDeployTaskFailed(task.ID, err.Error())
				} else if !reset {
					log.Printf("[deploy-worker %s] task %s was cancelled, skipping retry", workerID, task.ID)
				}
			} else {
				_ = d.db.MarkDeployTaskFailed(task.ID, err.Error())
				_ = d.db.UpdateCompanyDeploymentStatus(task.CompanySlug, "failed")
			}
		}
	}
}

func (d *Deployer) runDeploy(ctx context.Context, task *models.DeployTask) error {
	// VibeCloud projects deploy through a project-aware path keyed by the Project row.
	if task.ProjectID != nil {
		return d.runDeployProject(ctx, task)
	}

	deployment, err := d.db.GetCompanyDeployment(task.CompanySlug)
	log.Printf("[deployer] DEBUG existing deployment lookup: found=%v err=%v", deployment != nil, err)
	if deployment != nil {
		log.Printf("[deployer] DEBUG existing deployment: uuid=%q repo=%q fqdn=%q status=%q", deployment.CoolifyAppUUID, deployment.RepoURL, deployment.FQDN, deployment.Status)
	}
	if err != nil {
		// First deploy: need repo_url from the completed build task
		buildTask, err := d.db.GetLatestBuildTask(task.CompanySlug)
		if err != nil {
			return fmt.Errorf("no build task found for %s: %w", task.CompanySlug, err)
		}
		if buildTask.Status != "completed" {
			return fmt.Errorf("latest build for %s is not completed (status=%s)", task.CompanySlug, buildTask.Status)
		}

		port := d.cfg.TemplatePort
		if port == 0 {
			port = 3000
		}
		fqdn := fmt.Sprintf("https://%s.%s", task.CompanySlug, d.cfg.BaseDomain)
		giteaBase := strings.TrimRight(d.cfg.GiteaURL, "/")
		giteaHost := strings.TrimPrefix(strings.TrimPrefix(giteaBase, "https://"), "http://")
		repoURLForCoolify := fmt.Sprintf("https://%s@%s/%s/%s", d.cfg.GiteaToken, giteaHost, d.cfg.GiteaOrg, task.CompanySlug)
		cleanRepoURL := fmt.Sprintf("%s/%s/%s", giteaBase, d.cfg.GiteaOrg, task.CompanySlug)
		log.Printf("[deployer] repo for Coolify: %s (fqdn=%s)", cleanRepoURL, fqdn)

		// Check if Coolify already has an app for this slug (e.g. created manually)
		appUUID, err := d.coolify.FindAppByName(task.CompanySlug)
		if err != nil {
			log.Printf("[deployer] FindAppByName warning for %s: %v", task.CompanySlug, err)
		}

		if appUUID == "" {
			log.Printf("[deployer] creating Coolify app for %s (fqdn=%s)", task.CompanySlug, fqdn)
			appUUID, err = d.coolify.CreateGitApp(task.CompanySlug, repoURLForCoolify, "main", fqdn)
			if err != nil {
				return fmt.Errorf("create Coolify app: %w", err)
			}
			// /public endpoint may strip the hostname — patch immediately to ensure full URL is stored
			log.Printf("[deployer] patching git_repository after create to enforce full URL")
			if patchErr := d.coolify.UpdateGitRepository(appUUID, repoURLForCoolify); patchErr != nil {
				log.Printf("[deployer] WARNING: post-create patch failed: %v", patchErr)
			}
		} else {
			log.Printf("[deployer] found existing Coolify app %s — patching git_repository to %s", appUUID, cleanRepoURL)
			if err := d.coolify.UpdateGitRepository(appUUID, repoURLForCoolify); err != nil {
				log.Printf("[deployer] WARNING: could not patch git_repository for %s: %v", task.CompanySlug, err)
			}
		}

		deployment = &models.CompanyDeployment{
			ID:                 uuid.New().String(),
			CompanyID:          task.CompanyID,
			CompanySlug:        task.CompanySlug,
			CoolifyAppUUID:     appUUID,
			CoolifyProjectUUID: d.cfg.CoolifyProjectUUID,
			RepoURL:            fmt.Sprintf("%s/%s/%s", giteaBase, d.cfg.GiteaOrg, task.CompanySlug),
			Branch:             "main",
			FQDN:               fqdn,
			Status:             "creating_resource",
		}
		if err := d.db.CreateCompanyDeployment(deployment); err != nil {
			return fmt.Errorf("save company deployment: %w", err)
		}
		log.Printf("[deployer] created Coolify app uuid=%s for slug=%s", appUUID, task.CompanySlug)
	}

	_ = d.db.UpdateCompanyDeploymentStatus(task.CompanySlug, "deploying")

	envContent, envErr := d.fetchEnvFile(task.CompanySlug)
	if envErr != nil {
		log.Printf("[deployer] WARNING: could not fetch .env for %s: %v", task.CompanySlug, envErr)
	} else if envContent != "" {
		envs := parseEnvFile(envContent)
		if err := d.coolify.BulkSetEnvVars(deployment.CoolifyAppUUID, envs); err != nil {
			log.Printf("[deployer] WARNING: BulkSetEnvVars failed for %s: %v", task.CompanySlug, err)
		}
	}

	log.Printf("[deployer] triggering deploy for slug=%s app=%s", task.CompanySlug, deployment.CoolifyAppUUID)
	result, err := d.coolify.TriggerDeploy(deployment.CoolifyAppUUID)
	if err != nil {
		return fmt.Errorf("trigger deploy: %w", err)
	}
	log.Printf("[deployer] deployment triggered: deployment_uuid=%s", result.DeploymentUUID)

	if err := d.pollDeployment(ctx, task.CompanySlug, result.DeploymentUUID); err != nil {
		return err
	}

	_ = d.db.UpdateCompanyDeploymentStatus(task.CompanySlug, "running")
	if err := d.db.MarkDeployTaskCompleted(task.ID); err != nil {
		return err
	}

	go d.sendDeployNotification(task, deployment.FQDN)
	return nil
}

func (d *Deployer) sendDeployNotification(task *models.DeployTask, fqdn string) {
	if d.mailer == nil {
		return
	}
	company, err := d.db.FindCompanyBySlug(task.CompanySlug)
	if err != nil {
		log.Printf("[email] could not find company %s: %v", task.CompanySlug, err)
		return
	}
	user, err := d.db.FindUserById(strconv.FormatInt(company.UserID, 10))
	if err != nil {
		log.Printf("[email] could not find user %d: %v", company.UserID, err)
		return
	}
	if err := d.mailer.SendMVPDeployed(context.Background(), user.Email, email.MVPDeployedData{
		CompanyName: company.Name,
		DeployedURL: fqdn,
		Credits:     user.Credits,
	}); err != nil {
		log.Printf("[email] SendMVPDeployed failed for %s: %v", task.CompanySlug, err)
	}
}

func (d *Deployer) fetchEnvFile(slug string) (string, error) {
	giteaBase := strings.TrimRight(d.cfg.GiteaURL, "/")
	url := fmt.Sprintf("%s/api/v1/repos/%s/%s/raw/.env?ref=main&token=%s",
		giteaBase, d.cfg.GiteaOrg, slug, d.cfg.GiteaToken)
	resp, err := http.Get(url) //nolint:noctx
	if err != nil {
		return "", fmt.Errorf("fetch .env from Gitea: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return "", nil
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("fetch .env from Gitea: status %d", resp.StatusCode)
	}
	b, err := io.ReadAll(resp.Body)
	return string(b), err
}

func parseEnvFile(content string) map[string]string {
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

func (d *Deployer) pollDeployment(ctx context.Context, slug, deploymentUUID string) error {
	deadline := time.Now().Add(deployTimeout)
	ticker := time.NewTicker(deployPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("context cancelled while waiting for deployment %s", deploymentUUID)
		case <-ticker.C:
			if time.Now().After(deadline) {
				return fmt.Errorf("deployment %s timed out after %s", deploymentUUID, deployTimeout)
			}

			status, err := d.coolify.GetDeploymentStatus(deploymentUUID)
			if err != nil {
				log.Printf("[deployer] poll error for %s: %v (will retry)", slug, err)
				continue
			}

			log.Printf("[deployer] deployment %s status=%s (slug=%s)", deploymentUUID, status, slug)

			switch strings.ToLower(status) {
			case "finished":
				return nil
			case "failed", "failure", "error":
				return fmt.Errorf("Coolify deployment failed with status=%s", status)
			case "cancelled-by-user":
				return fmt.Errorf("Coolify deployment was cancelled")
			}
			// queued, in_progress: keep polling
		}
	}
}

