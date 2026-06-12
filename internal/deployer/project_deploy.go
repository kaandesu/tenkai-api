package deployer

import (
	"context"
	"fmt"
	"founders-toolkit-api/internal/crypto"
	"founders-toolkit-api/internal/email"
	"founders-toolkit-api/models"
	"log"
	"os"
	"strconv"
	"strings"
)

// secretKey is the master key for project env-var decryption. Must match
// projects.secretKey(): TENKAI_SECRET_KEY, then VIBECLOUD_SECRET_KEY, then HMAC_SECRET.
func secretKey() string {
	if k := os.Getenv("TENKAI_SECRET_KEY"); k != "" {
		return k
	}
	if k := os.Getenv("VIBECLOUD_SECRET_KEY"); k != "" {
		return k
	}
	return os.Getenv("HMAC_SECRET")
}

// runDeployProject deploys a Tenkai project: it deploys the project's Gitea
// repo (which the agent has dockerized) to Coolify, injecting env vars from the
// encrypted project_envs store. The Project row itself is the deployment record
// (coolify_app_uuid, fqdn, status).
func (d *Deployer) runDeployProject(ctx context.Context, task *models.DeployTask) error {
	p, err := d.db.GetProjectByID(*task.ProjectID)
	if err != nil {
		return fmt.Errorf("load project %d: %w", *task.ProjectID, err)
	}

	fqdn := fmt.Sprintf("https://%s.%s", p.Slug, d.cfg.BaseDomain)
	giteaBase := strings.TrimRight(d.cfg.GiteaURL, "/")
	giteaHost := strings.TrimPrefix(strings.TrimPrefix(giteaBase, "https://"), "http://")
	repoURLForCoolify := fmt.Sprintf("https://%s@%s/%s/%s", d.cfg.GiteaToken, giteaHost, d.cfg.GiteaOrg, p.Slug)

	appUUID := p.CoolifyAppUUID
	if appUUID == "" {
		if existing, ferr := d.coolify.FindAppByName(p.Slug); ferr == nil && existing != "" {
			appUUID = existing
		}
	}
	if appUUID == "" {
		log.Printf("[deployer] creating Coolify app for project %s (fqdn=%s)", p.Slug, fqdn)
		appUUID, err = d.coolify.CreateGitApp(p.Slug, repoURLForCoolify, p.DefaultBranch, fqdn)
		if err != nil {
			return fmt.Errorf("create Coolify app: %w", err)
		}
		if patchErr := d.coolify.UpdateGitRepository(appUUID, repoURLForCoolify); patchErr != nil {
			log.Printf("[deployer] WARNING: post-create patch failed: %v", patchErr)
		}
	} else {
		if err := d.coolify.UpdateGitRepository(appUUID, repoURLForCoolify); err != nil {
			log.Printf("[deployer] WARNING: could not patch git_repository for %s: %v", p.Slug, err)
		}
	}

	// Persist app UUID + fqdn on the project.
	p.CoolifyAppUUID = appUUID
	p.ServerUUID = d.coolify.ServerUUID()
	p.FQDN = fqdn
	p.Status = "deploying"
	if err := d.db.UpdateProject(&p); err != nil {
		log.Printf("[deployer] WARNING: could not update project %s: %v", p.Slug, err)
	}

	// Inject env vars from the encrypted store.
	if envs := d.projectEnvMap(p.ID); len(envs) > 0 {
		if err := d.coolify.BulkSetEnvVars(appUUID, envs); err != nil {
			log.Printf("[deployer] WARNING: BulkSetEnvVars failed for %s: %v", p.Slug, err)
		}
	}

	log.Printf("[deployer] triggering deploy for project=%s app=%s", p.Slug, appUUID)
	result, err := d.coolify.TriggerDeploy(appUUID)
	if err != nil {
		return fmt.Errorf("trigger deploy: %w", err)
	}

	if err := d.pollDeployment(ctx, p.Slug, result.DeploymentUUID); err != nil {
		_ = d.db.UpdateProjectStatus(p.ID, "failed", err.Error())
		return err
	}

	_ = d.db.UpdateProjectStatus(p.ID, "live", "")
	if err := d.db.MarkDeployTaskCompleted(task.ID); err != nil {
		return err
	}

	go d.sendProjectDeployNotification(p, fqdn)
	return nil
}

// projectEnvMap returns the decrypted env vars for a project, skipping required
// keys that have not been filled in yet.
func (d *Deployer) projectEnvMap(projectID int64) map[string]string {
	rows, err := d.db.GetProjectEnvs(projectID)
	if err != nil {
		log.Printf("[deployer] could not load project envs for %d: %v", projectID, err)
		return nil
	}
	out := map[string]string{}
	for _, e := range rows {
		if e.Value == "" {
			continue
		}
		plain, derr := crypto.Decrypt(e.Value, secretKey())
		if derr != nil {
			log.Printf("[deployer] decrypt env %s failed: %v", e.Key, derr)
			continue
		}
		out[e.Key] = plain
	}
	return out
}

func (d *Deployer) sendProjectDeployNotification(p models.Project, fqdn string) {
	if d.mailer == nil {
		return
	}
	user, err := d.db.FindUserById(strconv.FormatInt(p.UserID, 10))
	if err != nil {
		log.Printf("[email] could not find user %d: %v", p.UserID, err)
		return
	}
	if err := d.mailer.SendMVPDeployed(context.Background(), user.Email, email.MVPDeployedData{
		CompanyName: p.Name,
		DeployedURL: fqdn,
		Credits:     user.Credits,
	}); err != nil {
		log.Printf("[email] SendMVPDeployed failed for project %s: %v", p.Slug, err)
	}
}
