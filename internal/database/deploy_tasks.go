package database

import "founders-toolkit-api/models"

func (s *Service) CreateDeployTask(task *models.DeployTask) error {
	return s.DB.Create(task).Error
}

func (s *Service) GetLatestDeployTask(companySlug string) (models.DeployTask, error) {
	var task models.DeployTask
	err := s.DB.Where("company_slug = ?", companySlug).
		Order("created_at DESC").
		First(&task).Error
	return task, err
}

func (s *Service) GetLatestDeployTaskForProject(projectID int64, companySlug string) (models.DeployTask, error) {
	var task models.DeployTask
	err := s.DB.Where("project_id = ? OR (project_id IS NULL AND company_slug = ?)", projectID, companySlug).
		Order("created_at DESC").
		First(&task).Error
	return task, err
}

func (s *Service) HasActiveDeployTask(companySlug string) (bool, error) {
	var count int64
	err := s.DB.Model(&models.DeployTask{}).
		Where("company_slug = ? AND status IN ('queued','in_progress')", companySlug).
		Count(&count).Error
	return count > 0, err
}

func (s *Service) ClaimDeployTask(workerID string) (*models.DeployTask, error) {
	var task models.DeployTask
	err := s.DB.Raw(`
		UPDATE deploy_tasks
		SET status = 'in_progress',
		    worker_id = ?,
		    claimed_at = NOW(),
		    updated_at = NOW()
		WHERE id = (
		    SELECT id FROM deploy_tasks
		    WHERE status = 'queued'
		    ORDER BY created_at ASC
		    FOR UPDATE SKIP LOCKED
		    LIMIT 1
		)
		RETURNING *
	`, workerID).Scan(&task).Error
	if err != nil {
		return nil, err
	}
	if task.ID == "" {
		return nil, nil
	}
	return &task, nil
}

func (s *Service) MarkDeployTaskCompleted(id string) error {
	return s.DB.Exec(
		`UPDATE deploy_tasks SET status = 'completed', completed_at = NOW(), updated_at = NOW() WHERE id = ?`, id,
	).Error
}

func (s *Service) MarkDeployTaskFailed(id, errMsg string) error {
	return s.DB.Exec(
		`UPDATE deploy_tasks SET status = 'failed', error_msg = ?, updated_at = NOW() WHERE id = ?`,
		errMsg, id,
	).Error
}

func (s *Service) ResetDeployTaskToQueued(id string) (bool, error) {
	result := s.DB.Exec(
		`UPDATE deploy_tasks SET status = 'queued', worker_id = NULL, claimed_at = NULL, retry_count = retry_count + 1, updated_at = NOW() WHERE id = ? AND status = 'in_progress'`, id,
	)
	return result.RowsAffected > 0, result.Error
}

func (s *Service) CancelActiveDeployTask(companySlug string) (bool, error) {
	result := s.DB.Exec(`
		UPDATE deploy_tasks SET status = 'cancelled', updated_at = NOW()
		WHERE id = (
			SELECT id FROM deploy_tasks
			WHERE company_slug = ? AND status IN ('queued', 'in_progress')
			ORDER BY created_at DESC LIMIT 1
		)`, companySlug)
	return result.RowsAffected > 0, result.Error
}

func (s *Service) ListDeployTasks(companySlug string, limit, offset int) ([]models.DeployTask, error) {
	var tasks []models.DeployTask
	err := s.DB.Where("company_slug = ?", companySlug).
		Order("created_at DESC").Limit(limit).Offset(offset).Find(&tasks).Error
	return tasks, err
}

func (s *Service) RecoverStaleDeployTasks() error {
	return s.DB.Exec(`
		UPDATE deploy_tasks
		SET status = 'queued',
		    worker_id = NULL,
		    claimed_at = NULL,
		    retry_count = retry_count + 1,
		    updated_at = NOW()
		WHERE status = 'in_progress'
		  AND claimed_at < NOW() - INTERVAL '3 hours'
		  AND retry_count < max_retries
	`).Error
}
