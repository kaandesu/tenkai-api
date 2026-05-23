package database

import "founders-toolkit-api/models"

func (s *Service) GetLatestAgentPrompt(promptType string) (models.AgentPrompt, error) {
	var prompt models.AgentPrompt
	err := s.DB.Where("type = ?", promptType).Order("created_at DESC").First(&prompt).Error
	return prompt, err
}

func (s *Service) CreateAgentPrompt(prompt *models.AgentPrompt) error {
	return s.DB.Create(prompt).Error
}
