package database

import "founders-toolkit-api/models"

func (s *Service) CreateCompanyNextFeature(entry *models.CompanyNextFeature) error {
	return s.DB.Create(entry).Error
}

func (s *Service) GetNextFeaturesByCompanyID(companyID int64) ([]models.CompanyNextFeature, error) {
	var entries []models.CompanyNextFeature
	err := s.DB.Where("company_id = ?", companyID).Order("created_at DESC").Find(&entries).Error
	return entries, err
}

type NextFeatureCount struct {
	Feature string `json:"feature"`
	Count   int64  `json:"count"`
}

func (s *Service) GetNextFeaturesStats() ([]NextFeatureCount, error) {
	var results []NextFeatureCount
	err := s.DB.Raw(`
		SELECT unnest(features) AS feature, COUNT(*) AS count
		FROM company_next_features
		GROUP BY feature
		ORDER BY count DESC
	`).Scan(&results).Error
	return results, err
}

func (s *Service) GetAllNextFeatures(page, pageSize int) ([]models.CompanyNextFeature, int64, error) {
	var entries []models.CompanyNextFeature
	var total int64
	s.DB.Model(&models.CompanyNextFeature{}).Count(&total)
	err := s.DB.Order("created_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&entries).Error
	return entries, total, err
}
