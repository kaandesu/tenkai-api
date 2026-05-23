package database

import "founders-toolkit-api/models"

func (s *Service) CreateCompany(company *models.Company) error {
	return s.DB.Create(company).Error
}

func (s *Service) GetCompaniesByUserID(userID int64) ([]models.Company, error) {
	var companies []models.Company
	err := s.DB.Where("user_id = ?", userID).Find(&companies).Error
	return companies, err
}

func (s *Service) GetCompanyByID(id string, userID int64) (models.Company, error) {
	var company models.Company
	err := s.DB.Where("id = ? AND user_id = ?", id, userID).First(&company).Error
	return company, err
}

func (s *Service) UpdateCompany(id string, userID int64, updates map[string]any) (models.Company, error) {
	var company models.Company
	if err := s.DB.Where("id = ? AND user_id = ?", id, userID).First(&company).Error; err != nil {
		return company, err
	}
	err := s.DB.Model(&company).Updates(updates).Error
	return company, err
}

func (s *Service) DeleteCompany(id string, userID int64) error {
	var company models.Company
	if err := s.DB.Where("id = ? AND user_id = ?", id, userID).First(&company).Error; err != nil {
		return err
	}
	return s.DB.Delete(&company).Error
}

func (s *Service) GetCompanyByIDPublic(id int64) (models.Company, error) {
	var company models.Company
	err := s.DB.First(&company, id).Error
	return company, err
}

func (s *Service) FindCompanyBySlug(slug string) (models.Company, error) {
	var company models.Company
	err := s.DB.Where("slug = ?", slug).First(&company).Error
	return company, err
}
