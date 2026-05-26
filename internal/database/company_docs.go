package database

import (
	"founders-toolkit-api/models"

	"gorm.io/gorm"
)

func (s *Service) CreateCompanyDoc(doc *models.CompanyDoc) error {
	return s.DB.Create(doc).Error
}

func (s *Service) GetCompanyDoc(companyID string, userID int64) (models.CompanyDoc, error) {
	var doc models.CompanyDoc
	err := s.DB.Where("company_id = ? AND user_id = ?", companyID, userID).First(&doc).Error
	return doc, err
}

func (s *Service) UpdateCompanyDocField(companyID string, userID int64, field string, value string) error {
	result := s.DB.Model(&models.CompanyDoc{}).
		Where("company_id = ? AND user_id = ?", companyID, userID).
		Update(field, value)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (s *Service) UpdateCompanyDocIdeaJSON(companyID string, userID int64, idea models.JSONB) error {
	result := s.DB.Model(&models.CompanyDoc{}).
		Where("company_id = ? AND user_id = ?", companyID, userID).
		Update("idea_json", idea)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
