package database

import (
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/models"

	"gorm.io/gorm"
)

func (s *Service) SeedCompanyAgents(companyID, userID int64, cfg *config.AgentsConfig) error {
	for _, id := range cfg.Seed {
		a := cfg.FindAgentByID(id)
		if a == nil {
			continue
		}
		agent := models.CompanyAgent{
			UserID:    userID,
			CompanyID: companyID,
			Name:      a.Name,
			Title:     a.Title,
			Status:    a.Status,
		}
		if err := s.DB.Create(&agent).Error; err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) GetCompanyAgentsByCompanyID(companyID string, userID int64) ([]models.CompanyAgent, error) {
	var agents []models.CompanyAgent
	err := s.DB.Where("company_id = ? AND user_id = ?", companyID, userID).Find(&agents).Error
	return agents, err
}

func (s *Service) GetCompanyAgentByID(agentID string, companyID string, userID int64) (models.CompanyAgent, error) {
	var agent models.CompanyAgent
	err := s.DB.Where("id = ? AND company_id = ? AND user_id = ?", agentID, companyID, userID).First(&agent).Error
	return agent, err
}

func (s *Service) UpdateCompanyAgentStatus(agentID string, companyID string, userID int64, status string) error {
	result := s.DB.Model(&models.CompanyAgent{}).
		Where("id = ? AND company_id = ? AND user_id = ?", agentID, companyID, userID).
		Update("status", status)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
