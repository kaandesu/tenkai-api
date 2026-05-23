package database

import (
	"founders-toolkit-api/models"
	"time"

	"gorm.io/gorm"
)

func (s *Service) CreateLandingPage(lp *models.LandingPage) error {
	return s.DB.Create(lp).Error
}

func (s *Service) GetLatestLandingPageByCompany(companyID string, userID int64) (models.LandingPage, error) {
	var lp models.LandingPage
	err := s.DB.Where("company_id = ? AND user_id = ? AND status = 'completed'", companyID, userID).
		Order("created_at DESC").
		First(&lp).Error
	return lp, err
}

func (s *Service) GetLatestPublishedLandingPage(companyID string, userID int64) (models.LandingPage, error) {
	var lp models.LandingPage
	err := s.DB.Where("company_id = ? AND user_id = ? AND published = true", companyID, userID).
		Order("published_at DESC").
		First(&lp).Error
	return lp, err
}

func (s *Service) CountLandingPagesByCompany(companyID string, userID int64) (int64, error) {
	var count int64
	err := s.DB.Model(&models.LandingPage{}).
		Where("company_id = ? AND user_id = ? AND status = 'completed'", companyID, userID).
		Count(&count).Error
	return count, err
}

func (s *Service) GetLandingPagesByCompany(companyID string, userID int64) ([]models.LandingPageEntry, error) {
	var entries []models.LandingPageEntry
	err := s.DB.Model(&models.LandingPage{}).
		Select("id, created_at, html, status, published, slug, published_at").
		Where("company_id = ? AND user_id = ? AND status != 'failed'", companyID, userID).
		Order("created_at DESC").
		Find(&entries).Error
	return entries, err
}

func (s *Service) FinalizeLandingPage(id int64, html, status string) error {
	return s.DB.Model(&models.LandingPage{}).
		Where("id = ?", id).
		Updates(map[string]any{"html": html, "status": status}).Error
}

func (s *Service) GetLandingPageBySlug(slug string) (models.LandingPage, error) {
	var lp models.LandingPage
	err := s.DB.Where("slug = ?", slug).First(&lp).Error
	return lp, err
}

func (s *Service) SetLandingPagePublished(pageID string, companyID string, userID int64, published bool) error {
	updates := map[string]any{"published": published, "published_at": nil}
	if published {
		now := time.Now()
		updates["published_at"] = now
	}
	result := s.DB.Model(&models.LandingPage{}).
		Where("id = ? AND company_id = ? AND user_id = ?", pageID, companyID, userID).
		Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (s *Service) GetLandingPageByID(pageID string, companyID string, userID int64) (models.LandingPage, error) {
	var lp models.LandingPage
	err := s.DB.Where("id = ? AND company_id = ? AND user_id = ?", pageID, companyID, userID).First(&lp).Error
	return lp, err
}

func (s *Service) GetLandingPagesByUserID(userID int64) ([]models.LandingPage, error) {
	var pages []models.LandingPage
	err := s.DB.Where("user_id = ?", userID).Order("created_at DESC").Find(&pages).Error
	return pages, err
}
