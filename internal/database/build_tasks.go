package database

import "founders-toolkit-api/models"

func (s *Service) CreateBuildTask(task *models.BuildTask) error {
	return s.DB.Create(task).Error
}

func (s *Service) GetLatestBuildTask(companySlug string) (models.BuildTask, error) {
	var task models.BuildTask
	err := s.DB.Where("company_slug = ?", companySlug).
		Order("created_at DESC").
		First(&task).Error
	return task, err
}

func (s *Service) GetLatestBuildTaskForProject(projectID int64, companySlug string) (models.BuildTask, error) {
	var task models.BuildTask
	err := s.DB.Where("project_id = ? OR (project_id IS NULL AND company_slug = ?)", projectID, companySlug).
		Order("created_at DESC").
		First(&task).Error
	return task, err
}

func (s *Service) GetBuildHistory(companySlug string) ([]models.BuildTask, error) {
	var tasks []models.BuildTask
	err := s.DB.Where("company_slug = ?", companySlug).
		Order("created_at DESC").
		Find(&tasks).Error
	return tasks, err
}

func (s *Service) GetLastCompletedBuildTask(companySlug string) (models.BuildTask, error) {
	var task models.BuildTask
	err := s.DB.Where("company_slug = ? AND status = 'completed'", companySlug).
		Order("created_at DESC").
		First(&task).Error
	return task, err
}

func (s *Service) HasAnyBuildTask(companySlug string) (bool, error) {
	var count int64
	err := s.DB.Model(&models.BuildTask{}).
		Where("company_slug = ?", companySlug).
		Count(&count).Error
	return count > 0, err
}

func (s *Service) HasActiveBuildTask(companySlug string) (bool, error) {
	var count int64
	err := s.DB.Model(&models.BuildTask{}).
		Where("company_slug = ? AND status IN ('queued','in_progress')", companySlug).
		Count(&count).Error
	return count > 0, err
}

func (s *Service) UpdateBuildTask(task *models.BuildTask) error {
	return s.DB.Save(task).Error
}

func (s *Service) ClaimBuildTask(workerID string) (*models.BuildTask, error) {
	var task models.BuildTask
	err := s.DB.Raw(`
		UPDATE build_tasks
		SET status = 'in_progress',
		    worker_id = ?,
		    claimed_at = NOW(),
		    updated_at = NOW()
		WHERE id = (
		    SELECT id FROM build_tasks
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

func (s *Service) MarkBuildTaskFailed(id, errMsg string) error {
	return s.DB.Exec(
		`UPDATE build_tasks SET status = 'failed', error_msg = ?, updated_at = NOW() WHERE id = ?`,
		errMsg, id,
	).Error
}

func (s *Service) MarkBuildTaskCompleted(id string) error {
	return s.DB.Exec(
		`UPDATE build_tasks SET status = 'completed', completed_at = NOW(), updated_at = NOW() WHERE id = ?`, id,
	).Error
}

func (s *Service) ResetBuildTaskToQueued(id string) error {
	return s.DB.Exec(
		`UPDATE build_tasks SET status = 'queued', worker_id = NULL, claimed_at = NULL, retry_count = retry_count + 1, updated_at = NOW() WHERE id = ?`, id,
	).Error
}

func (s *Service) RecoverStaleBuildTasks() error {
	return s.DB.Exec(`
		UPDATE build_tasks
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

func (s *Service) IncrementBuildTaskRetry(id string) error {
	return s.DB.Exec(
		`UPDATE build_tasks SET retry_count = retry_count + 1, updated_at = NOW() WHERE id = ?`, id,
	).Error
}

func (s *Service) UpdateBuildTaskPlan(id string, plan models.JSONB) error {
	return s.DB.Model(&models.BuildTask{}).
		Where("id = ?", id).
		Update("plan", plan).Error
}

func (s *Service) UpdateBuildTaskProgress(id string, progress models.JSONB) error {
	return s.DB.Model(&models.BuildTask{}).
		Where("id = ?", id).
		Update("progress", progress).Error
}
