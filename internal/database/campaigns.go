package database

import (
	"encoding/json"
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
	// one_off campaigns are the invisible "stealth" campaigns for ad-hoc posts —
	// never surface them in the Campaigns list.
	err := s.DB.Where("company_id = ? AND user_id = ? AND one_off = false", companyID, userID).
		Order("created_at DESC").
		Find(&campaigns).Error
	return campaigns, err
}

// GetOrCreateOneOffCampaign returns the company's single invisible one-off
// campaign, creating it on first use. The given platform is unioned into the
// campaign's platform list so the same hidden campaign serves every platform.
func (s *Service) GetOrCreateOneOffCampaign(companyID, userID int64, platform string, defaultVoice string) (models.Campaign, error) {
	var c models.Campaign
	err := s.DB.Where("company_id = ? AND user_id = ? AND one_off = true", companyID, userID).First(&c).Error
	if err == nil {
		// Union the requested platform into the existing campaign if missing.
		var platforms []string
		_ = json.Unmarshal(c.Platforms, &platforms)
		if platform != "" && !containsString(platforms, platform) {
			platforms = append(platforms, platform)
			b, _ := json.Marshal(platforms)
			c.Platforms = models.JSONB(b)
			_ = s.DB.Model(&models.Campaign{}).Where("id = ?", c.ID).Update("platforms", c.Platforms).Error
		}
		return c, nil
	}
	if err != gorm.ErrRecordNotFound {
		return c, err
	}

	platforms := []string{}
	if platform != "" {
		platforms = []string{platform}
	}
	pb, _ := json.Marshal(platforms)
	c = models.Campaign{
		UserID:    userID,
		CompanyID: companyID,
		Name:      "One-off",
		Brief:     "Single ad-hoc post.",
		Voice:     defaultVoice,
		Platforms: models.JSONB(pb),
		Status:    "draft",
		OneOff:    true,
	}
	if cErr := s.DB.Create(&c).Error; cErr != nil {
		// A concurrent request may have created it first (unique index); re-fetch.
		if reErr := s.DB.Where("company_id = ? AND user_id = ? AND one_off = true", companyID, userID).First(&c).Error; reErr == nil {
			return c, nil
		}
		return c, cErr
	}
	return c, nil
}

func containsString(xs []string, target string) bool {
	for _, x := range xs {
		if x == target {
			return true
		}
	}
	return false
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
	q := s.DB.Where("company_id = ? AND user_id = ? AND status IN (?)", companyID, userID, []string{"completed", "rendering"})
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

// PublicArtifactRow enriches a SocialArtifact with denormalised company info for
// the unauthenticated /public/social feed.
type PublicArtifactRow struct {
	models.SocialArtifact
	CompanyName string `json:"company_name"`
	CompanyLogo string `json:"company_logo"`
	// LandingURL is the last published landing-page path (/p/<slug>) for the
	// artifact's company, or the company's custom landing_page_url as a fallback.
	LandingURL string `json:"landing_url"`
}

// GetPublicArtifacts returns up to limit completed video/image artifacts across
// all companies, joined with enough company context for the public feed.
// Landing URL priority: deployed MVP FQDN → last published landing page → company.landing_page_url.
func (s *Service) GetPublicArtifacts(limit int) ([]PublicArtifactRow, error) {
	var rows []PublicArtifactRow
	err := s.DB.Raw(`
		SELECT
			sa.*,
			c.name     AS company_name,
			c.logo_url AS company_logo,
			COALESCE(
				NULLIF((
					SELECT cd.fqdn
					FROM company_deployments cd
					WHERE cd.company_id = sa.company_id
					  AND cd.status NOT IN ('destroyed', 'creating_resource')
					  AND cd.fqdn <> ''
					LIMIT 1
				), ''),
				NULLIF((
					SELECT '/p/' || lp.slug
					FROM landing_pages lp
					WHERE lp.company_id = sa.company_id AND lp.published = true
					ORDER BY lp.published_at DESC
					LIMIT 1
				), ''),
				NULLIF(c.landing_page_url, ''),
				''
			) AS landing_url
		FROM social_artifacts sa
		JOIN companies c ON c.id = sa.company_id
		WHERE sa.status = 'completed'
		  AND sa.type IN ('video', 'image')
		ORDER BY sa.created_at DESC
		LIMIT ?
	`, limit).Scan(&rows).Error
	return rows, err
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

// TimeoutStaleRenderJobs marks in_progress jobs that have been running longer
// than the given duration as failed, and sets their artifact status to failed too.
func (s *Service) TimeoutStaleRenderJobs(olderThan time.Duration) (int64, error) {
	cutoff := time.Now().Add(-olderThan)
	res := s.DB.Exec(`
		UPDATE render_jobs SET status = 'failed', error_msg = 'render timeout'
		WHERE status = 'in_progress' AND claimed_at < ?`, cutoff)
	if res.Error != nil {
		return 0, res.Error
	}
	if res.RowsAffected > 0 {
		s.DB.Exec(`
			UPDATE social_artifacts SET status = 'failed'
			WHERE status = 'rendering' AND updated_at < ?`, cutoff)
	}
	return res.RowsAffected, nil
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
