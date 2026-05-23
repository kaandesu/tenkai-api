package database

import (
	"founders-toolkit-api/models"
	"time"
)

func (s *Service) CreateScheduledJob(job *models.ScheduledJob) error {
	return s.DB.Create(job).Error
}

func (s *Service) GetScheduledJobByID(id int64) (models.ScheduledJob, error) {
	var job models.ScheduledJob
	err := s.DB.First(&job, id).Error
	return job, err
}

func (s *Service) GetScheduledJobsByCompany(companyID string, userID int64) ([]models.ScheduledJob, error) {
	var jobs []models.ScheduledJob
	err := s.DB.Where("company_id = ? AND user_id = ?", companyID, userID).Find(&jobs).Error
	return jobs, err
}

func (s *Service) UpdateScheduledJob(id int64, updates map[string]any) error {
	return s.DB.Model(&models.ScheduledJob{}).Where("id = ?", id).Updates(updates).Error
}

func (s *Service) DeleteScheduledJob(id int64, userID int64) error {
	return s.DB.Where("id = ? AND user_id = ?", id, userID).Delete(&models.ScheduledJob{}).Error
}

func (s *Service) GetDueJobs(window time.Duration) ([]models.ScheduledJob, error) {
	var jobs []models.ScheduledJob
	cutoff := time.Now().Add(window)
	err := s.DB.Where("status = ? AND next_run_at <= ?", "active", cutoff).Find(&jobs).Error
	return jobs, err
}

func (s *Service) MarkJobRun(id int64, lastStatus string, nextRunAt time.Time) error {
	now := time.Now()
	return s.DB.Model(&models.ScheduledJob{}).Where("id = ?", id).
		Updates(map[string]any{
			"last_run_at": now,
			"last_status": lastStatus,
			"next_run_at": nextRunAt,
			"updated_at":  now,
		}).Error
}
