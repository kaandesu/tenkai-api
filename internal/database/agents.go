package database

import "founders-toolkit-api/models"

func (s *Service) CreateAgent(agent *models.Agent) error {
	return s.DB.Create(agent).Error
}

func (s *Service) GetAgentsByUserID(userID int64) ([]models.Agent, error) {
	var agents []models.Agent
	err := s.DB.Where("user_id = ?", userID).Find(&agents).Error
	return agents, err
}

func (s *Service) GetAgentByID(id string, userID int64) (models.Agent, error) {
	var agent models.Agent
	err := s.DB.Where("id = ? AND user_id = ?", id, userID).First(&agent).Error
	return agent, err
}

func (s *Service) DeleteAgent(id string, userID int64) error {
	var agent models.Agent
	if err := s.DB.Where("id = ? AND user_id = ?", id, userID).First(&agent).Error; err != nil {
		return err
	}
	return s.DB.Delete(&agent).Error
}

func (s *Service) UpdateAgent(id string, userID int64, updates map[string]any) (models.Agent, error) {
	var agent models.Agent
	if err := s.DB.Where("id = ? AND user_id = ?", id, userID).First(&agent).Error; err != nil {
		return agent, err
	}
	err := s.DB.Model(&agent).Updates(updates).Error
	return agent, err
}
