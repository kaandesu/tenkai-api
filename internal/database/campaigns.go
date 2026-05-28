package database

import (
	"fmt"
	"founders-toolkit-api/models"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ---- Campaigns ----

func (s *Service) CreateCampaign(c *models.Campaign) error {
	return s.DB.Create(c).Error
}

func (s *Service) GetCampaignsByCompany(companyID string, userID int64) ([]models.Campaign, error) {
	var campaigns []models.Campaign
	err := s.DB.Where("company_id = ? AND user_id = ?", companyID, userID).
		Order("created_at DESC").
		Find(&campaigns).Error
	return campaigns, err
}

func (s *Service) GetCampaignByID(campaignID, companyID string, userID int64) (models.Campaign, error) {
	var c models.Campaign
	err := s.DB.Where("id = ? AND company_id = ? AND user_id = ?", campaignID, companyID, userID).First(&c).Error
	return c, err
}

func (s *Service) UpdateCampaign(campaignID, companyID string, userID int64, fields map[string]any) error {
	return s.DB.Model(&models.Campaign{}).
		Where("id = ? AND company_id = ? AND user_id = ?", campaignID, companyID, userID).
		Updates(fields).Error
}

func (s *Service) DeleteCampaign(campaignID, companyID string, userID int64) error {
	return s.DB.Where("id = ? AND company_id = ? AND user_id = ?", campaignID, companyID, userID).
		Delete(&models.Campaign{}).Error
}

// ---- Social artifacts ----

func (s *Service) CreateSocialArtifact(a *models.SocialArtifact) error {
	return s.DB.Create(a).Error
}

func (s *Service) GetSocialArtifactsByCompany(companyID string, userID int64, campaignID, platform string) ([]models.SocialArtifact, error) {
	var artifacts []models.SocialArtifact
	q := s.DB.Where("company_id = ? AND user_id = ?", companyID, userID)
	if campaignID != "" {
		q = q.Where("campaign_id = ?", campaignID)
	}
	if platform != "" {
		// Match either the direct platform column OR membership in meta.platforms
		// (one shared render targets multiple platforms via that array).
		q = q.Where("(platform = ? OR meta->'platforms' @> ?::jsonb)", platform, fmt.Sprintf(`["%s"]`, platform))
	}
	err := q.Order("created_at DESC").Find(&artifacts).Error
	return artifacts, err
}

// MarkArtifactPublished stamps published_at = NOW() for the artifact, scoped
// to the user + company so users can't toggle others' artifacts.
func (s *Service) MarkArtifactPublished(artifactID int64, userID, companyID int64) error {
	return s.DB.Model(&models.SocialArtifact{}).
		Where("id = ? AND user_id = ? AND company_id = ?", artifactID, userID, companyID).
		Update("published_at", time.Now()).Error
}

func (s *Service) GetSocialArtifactByID(artifactID int64) (models.SocialArtifact, error) {
	var a models.SocialArtifact
	err := s.DB.Where("id = ?", artifactID).First(&a).Error
	return a, err
}

func (s *Service) UpdateSocialArtifact(artifactID int64, fields map[string]any) error {
	return s.DB.Model(&models.SocialArtifact{}).
		Where("id = ?", artifactID).
		Updates(fields).Error
}

// ---- Render jobs ----

func (s *Service) CreateRenderJob(j *models.RenderJob) error {
	return s.DB.Create(j).Error
}

// ClaimRenderJob atomically grabs the oldest queued job and marks it in_progress.
// Returns gorm.ErrRecordNotFound when the queue is empty.
func (s *Service) ClaimRenderJob(workerID string) (models.RenderJob, error) {
	var job models.RenderJob
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		var jobs []models.RenderJob
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("status = ?", "queued").
			Order("created_at ASC").
			Limit(1).
			Find(&jobs).Error; err != nil {
			return err
		}
		if len(jobs) == 0 {
			return gorm.ErrRecordNotFound
		}
		job = jobs[0]
		now := time.Now()
		return tx.Model(&models.RenderJob{}).
			Where("id = ?", job.ID).
			Updates(map[string]any{
				"status":     "in_progress",
				"worker_id":  workerID,
				"claimed_at": now,
			}).Error
	})
	return job, err
}

func (s *Service) CompleteRenderJob(jobID string) error {
	now := time.Now()
	return s.DB.Model(&models.RenderJob{}).
		Where("id = ?", jobID).
		Updates(map[string]any{
			"status":       "completed",
			"completed_at": now,
		}).Error
}

// FailRenderJob marks the job failed and records the error, incrementing the retry count.
func (s *Service) FailRenderJob(jobID, errMsg string) error {
	return s.DB.Model(&models.RenderJob{}).
		Where("id = ?", jobID).
		Updates(map[string]any{
			"status":      "failed",
			"error_msg":   errMsg,
			"retry_count": gorm.Expr("retry_count + 1"),
		}).Error
}
