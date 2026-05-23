package database

import "founders-toolkit-api/models"

func (s *Service) CreateAgentTask(task *models.AgentTask) error {
	return s.DB.Create(task).Error
}

func (s *Service) GetAgentTasks(agentID string, userID int64) ([]models.AgentTask, error) {
	var tasks []models.AgentTask
	err := s.DB.Where("agent_id = ? AND user_id = ?", agentID, userID).Find(&tasks).Error
	return tasks, err
}

func (s *Service) GetAgentPlan(companyID string, userID int64, planType string) (models.AgentPlan, error) {
	var plan models.AgentPlan
	err := s.DB.Where("company_id = ? AND user_id = ? AND type = ?", companyID, userID, planType).First(&plan).Error
	return plan, err
}

func (s *Service) CreateAgentPlan(plan *models.AgentPlan) error {
	return s.DB.Create(plan).Error
}
