package database

import (
	"fmt"

	"founders-toolkit-api/models"
)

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

// UpsertAgentPlan inserts or updates a plan for (company_id, user_id, type).
// If a row already exists it is overwritten with the new plan + hash.
func (s *Service) UpsertAgentPlan(companyID string, userID int64, planType, plan, contextHash string) error {
	var existing models.AgentPlan
	err := s.DB.Where("company_id = ? AND user_id = ? AND type = ?", companyID, userID, planType).First(&existing).Error
	if err != nil {
		// No existing row — create
		return s.DB.Create(&models.AgentPlan{
			CompanyID:   mustParseID(companyID),
			UserID:      userID,
			Type:        planType,
			Plan:        plan,
			ContextHash: contextHash,
		}).Error
	}
	// Row exists — update plan + hash
	return s.DB.Model(&existing).Updates(map[string]any{
		"plan":         plan,
		"context_hash": contextHash,
	}).Error
}

func mustParseID(s string) int64 {
	var id int64
	fmt.Sscanf(s, "%d", &id)
	return id
}
