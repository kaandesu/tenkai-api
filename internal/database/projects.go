package database

import (
	"founders-toolkit-api/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ---- Projects ----

func (s *Service) CreateProject(p *models.Project) error {
	return s.DB.Create(p).Error
}

func (s *Service) GetProjectBySlug(slug string) (models.Project, error) {
	var p models.Project
	err := s.DB.Where("slug = ?", slug).First(&p).Error
	return p, err
}

func (s *Service) GetProjectBySlugForUser(slug string, userID int64) (models.Project, error) {
	var p models.Project
	err := s.DB.Where("slug = ? AND user_id = ?", slug, userID).First(&p).Error
	return p, err
}

func (s *Service) GetProjectByID(id int64) (models.Project, error) {
	var p models.Project
	err := s.DB.Where("id = ?", id).First(&p).Error
	return p, err
}

func (s *Service) GetProjectByIDForUser(id, userID int64) (models.Project, error) {
	var p models.Project
	err := s.DB.Where("id = ? AND user_id = ?", id, userID).First(&p).Error
	return p, err
}

func (s *Service) ListProjectsByUser(userID int64) ([]models.Project, error) {
	var ps []models.Project
	err := s.DB.Where("user_id = ?", userID).Order("created_at DESC").Find(&ps).Error
	return ps, err
}

// GetProjectsByOriginURL returns all of a user's projects sourced from the given URL.
// Used by ScanRepo to warn the agent when the same repo is already deployed.
func (s *Service) GetProjectsByOriginURL(originURL string, userID int64) ([]models.Project, error) {
	var ps []models.Project
	err := s.DB.Where("origin_url = ? AND user_id = ?", originURL, userID).
		Order("created_at DESC").Find(&ps).Error
	return ps, err
}

// GetProjectByGithubRepoID finds a user's project for a given GitHub repo id,
// used to avoid creating duplicate drafts for the same repo.
func (s *Service) GetProjectByGithubRepoID(userID, repoID int64) (models.Project, error) {
	var p models.Project
	err := s.DB.Where("user_id = ? AND github_repo_id = ?", userID, repoID).First(&p).Error
	return p, err
}

// GetProjectsByGithubRepoID returns every project bound to a GitHub repo id,
// across users. Used by the push webhook to route an event to its project(s).
func (s *Service) GetProjectsByGithubRepoID(repoID int64) ([]models.Project, error) {
	var ps []models.Project
	err := s.DB.Where("github_repo_id = ?", repoID).Find(&ps).Error
	return ps, err
}

func (s *Service) UpdateProject(p *models.Project) error {
	return s.DB.Save(p).Error
}

func (s *Service) UpdateProjectStatus(id int64, status, lastErr string) error {
	return s.DB.Model(&models.Project{}).Where("id = ?", id).
		Updates(map[string]any{"status": status, "last_error": lastErr, "updated_at": gorm.Expr("NOW()")}).Error
}

func (s *Service) DeleteProject(id int64) error {
	return s.DB.Where("id = ?", id).Delete(&models.Project{}).Error
}

// ---- Project env vars (values stored already-encrypted by the caller) ----

// UpsertProjectEnv inserts or updates a single env var by (project_id, key).
func (s *Service) UpsertProjectEnv(e *models.ProjectEnv) error {
	return s.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "project_id"}, {Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{"value_encrypted", "is_secret", "source", "required", "updated_at"}),
	}).Create(e).Error
}

func (s *Service) GetProjectEnvs(projectID int64) ([]models.ProjectEnv, error) {
	var envs []models.ProjectEnv
	err := s.DB.Where("project_id = ?", projectID).Order("key ASC").Find(&envs).Error
	return envs, err
}

func (s *Service) DeleteProjectEnv(projectID int64, key string) error {
	return s.DB.Where("project_id = ? AND key = ?", projectID, key).Delete(&models.ProjectEnv{}).Error
}

// MarkProjectEnvRequired records a key the agent discovered the app needs,
// without overwriting a value the user may have already set.
func (s *Service) MarkProjectEnvRequired(projectID int64, key string) error {
	return s.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "project_id"}, {Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{"required", "updated_at"}),
	}).Create(&models.ProjectEnv{ProjectID: projectID, Key: key, Source: "agent", Required: true}).Error
}

// ---- Project add-ons ----

func (s *Service) CreateProjectAddon(a *models.ProjectAddon) error {
	return s.DB.Create(a).Error
}

func (s *Service) GetProjectAddons(projectID int64) ([]models.ProjectAddon, error) {
	var addons []models.ProjectAddon
	err := s.DB.Where("project_id = ?", projectID).Order("created_at DESC").Find(&addons).Error
	return addons, err
}

func (s *Service) UpdateProjectAddon(a *models.ProjectAddon) error {
	return s.DB.Save(a).Error
}

// ---- Project stats (analytics) ----

type ProjectStats struct {
	Status          string  `json:"status"`
	FQDN            string  `json:"fqdn"`
	UptimeSince     *string `json:"uptime_since"` // ISO timestamp of first successful deploy
	TotalDeploys    int64   `json:"total_deploy_count"`
	LastDeployAt    *string `json:"last_deploy_at"`
	LastDeployState string  `json:"last_deploy_status"`
}

func (s *Service) GetProjectStats(slug string) (ProjectStats, error) {
	var stats ProjectStats
	// Pull status + fqdn from project row.
	var p struct {
		Status string `gorm:"column:status"`
		FQDN   string `gorm:"column:fqdn"`
	}
	if err := s.DB.Raw(`SELECT status, fqdn FROM projects WHERE slug = ?`, slug).Scan(&p).Error; err != nil {
		return stats, err
	}
	stats.Status = p.Status
	stats.FQDN = p.FQDN

	// Total deploy count.
	s.DB.Raw(`SELECT COUNT(*) FROM deploy_tasks WHERE company_slug = ?`, slug).Scan(&stats.TotalDeploys)

	// First successful deploy (uptime since).
	var firstDone string
	s.DB.Raw(`SELECT completed_at FROM deploy_tasks WHERE company_slug = ? AND status = 'completed' ORDER BY completed_at ASC LIMIT 1`, slug).Scan(&firstDone)
	if firstDone != "" {
		stats.UptimeSince = &firstDone
	}

	// Latest deploy.
	var last struct {
		Status      string  `gorm:"column:status"`
		CompletedAt *string `gorm:"column:completed_at"`
	}
	s.DB.Raw(`SELECT status, completed_at FROM deploy_tasks WHERE company_slug = ? ORDER BY created_at DESC LIMIT 1`, slug).Scan(&last)
	stats.LastDeployState = last.Status
	stats.LastDeployAt = last.CompletedAt

	return stats, nil
}

func (s *Service) GetProjectStatsForProject(projectID int64, slug string) (ProjectStats, error) {
	var stats ProjectStats
	var p struct {
		Status string `gorm:"column:status"`
		FQDN   string `gorm:"column:fqdn"`
	}
	if err := s.DB.Raw(`SELECT status, fqdn FROM projects WHERE id = ?`, projectID).Scan(&p).Error; err != nil {
		return stats, err
	}
	stats.Status = p.Status
	stats.FQDN = p.FQDN

	taskFilter := "(project_id = ? OR (project_id IS NULL AND company_slug = ?))"
	s.DB.Raw(`SELECT COUNT(*) FROM deploy_tasks WHERE `+taskFilter, projectID, slug).Scan(&stats.TotalDeploys)

	var firstDone string
	s.DB.Raw(`SELECT completed_at FROM deploy_tasks WHERE `+taskFilter+` AND status = 'completed' ORDER BY completed_at ASC LIMIT 1`, projectID, slug).Scan(&firstDone)
	if firstDone != "" {
		stats.UptimeSince = &firstDone
	}

	var last struct {
		Status      string  `gorm:"column:status"`
		CompletedAt *string `gorm:"column:completed_at"`
	}
	s.DB.Raw(`SELECT status, completed_at FROM deploy_tasks WHERE `+taskFilter+` ORDER BY created_at DESC LIMIT 1`, projectID, slug).Scan(&last)
	stats.LastDeployState = last.Status
	stats.LastDeployAt = last.CompletedAt

	return stats, nil
}

// GetDeployHistory returns the last N deploy tasks for a project slug,
// ordered newest-first, for building a history chart.
func (s *Service) GetDeployHistory(slug string, limit int) ([]models.DeployTask, error) {
	var tasks []models.DeployTask
	err := s.DB.Where("company_slug = ?", slug).
		Order("created_at DESC").Limit(limit).Find(&tasks).Error
	return tasks, err
}

func (s *Service) GetDeployHistoryForProject(projectID int64, slug string, limit int) ([]models.DeployTask, error) {
	var tasks []models.DeployTask
	err := s.DB.Where("project_id = ? OR (project_id IS NULL AND company_slug = ?)", projectID, slug).
		Order("created_at DESC").Limit(limit).Find(&tasks).Error
	return tasks, err
}

// ---- Marketplace ----

func (s *Service) ListMarketplaceTemplates() ([]models.MarketplaceTemplate, error) {
	var ts []models.MarketplaceTemplate
	err := s.DB.Where("enabled = ?", true).Order("name ASC").Find(&ts).Error
	return ts, err
}

func (s *Service) GetMarketplaceTemplate(slug string) (models.MarketplaceTemplate, error) {
	var t models.MarketplaceTemplate
	err := s.DB.Where("slug = ?", slug).First(&t).Error
	return t, err
}
