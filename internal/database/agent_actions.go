package database

import "founders-toolkit-api/models"

func (s *Service) CreateAgentAction(action *models.AgentAction) error {
	return s.DB.Create(action).Error
}

func (s *Service) GetAllAgentActions(userID int64) ([]models.AgentAction, error) {
	var actions []models.AgentAction
	err := s.DB.
		Joins("JOIN company_agents ON company_agents.id = agent_actions.agent_id").
		Joins("JOIN companies ON companies.id = company_agents.company_id").
		Where("companies.user_id = ?", userID).
		Order("agent_actions.created_at DESC").
		Find(&actions).Error
	return actions, err
}

func (s *Service) GetAgentActionsPaginated(userID int64, start, end int) ([]models.AgentAction, error) {
	var actions []models.AgentAction
	limit := end - start
	if limit <= 0 {
		return actions, nil
	}
	err := s.DB.
		Joins("JOIN company_agents ON company_agents.id = agent_actions.agent_id").
		Joins("JOIN companies ON companies.id = company_agents.company_id").
		Where("companies.user_id = ?", userID).
		Order("agent_actions.created_at DESC").
		Offset(start).Limit(limit).
		Find(&actions).Error
	return actions, err
}

func (s *Service) GetAgentActionsByCompany(companyID string, userID int64, limit int) ([]models.AgentAction, error) {
	var actions []models.AgentAction
	err := s.DB.
		Joins("JOIN company_agents ON company_agents.id = agent_actions.agent_id").
		Where("company_agents.company_id = ? AND company_agents.user_id = ?", companyID, userID).
		Order("agent_actions.created_at DESC").
		Limit(limit).
		Find(&actions).Error
	return actions, err
}
