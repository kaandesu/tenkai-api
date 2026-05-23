package database

import "founders-toolkit-api/models"

func (s *Service) CreateCompanyDeployment(d *models.CompanyDeployment) error {
	return s.DB.Create(d).Error
}

func (s *Service) GetCompanyDeployment(companySlug string) (*models.CompanyDeployment, error) {
	var d models.CompanyDeployment
	err := s.DB.Where("company_slug = ?", companySlug).First(&d).Error
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (s *Service) UpdateCompanyDeploymentStatus(companySlug, status string) error {
	return s.DB.Exec(
		`UPDATE company_deployments SET status = ?, updated_at = NOW() WHERE company_slug = ?`,
		status, companySlug,
	).Error
}

func (s *Service) DeleteCompanyDeployment(companySlug string) error {
	return s.DB.Exec(
		`UPDATE company_deployments SET status = 'destroyed', updated_at = NOW() WHERE company_slug = ?`,
		companySlug,
	).Error
}
