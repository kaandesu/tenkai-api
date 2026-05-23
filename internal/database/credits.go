package database

import (
	"founders-toolkit-api/models"

	"gorm.io/gorm"
)

func (s *Service) DeductUserCredits(userID int64, amount int) error {
	result := s.DB.Model(&models.User{}).
		Where("id = ? AND credits >= ?", userID, amount).
		UpdateColumn("credits", gorm.Expr("credits - ?", amount))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (s *Service) ClaimInvestment(userID int64) error {
	result := s.DB.Model(&models.User{}).
		Where("id = ? AND invested = FALSE", userID).
		Updates(map[string]any{
			"invested": true,
			"credits":  gorm.Expr("credits + ?", 500),
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrAlreadyInvested
	}
	return nil
}

type CompanyCreditSummary struct {
	CompanyID    int64  `json:"company_id"`
	CompanyName  string `json:"company_name"`
	TotalCredits int64  `json:"total_credits"`
}

func (s *Service) GetCreditSpendByUserID(userID int64) ([]CompanyCreditSummary, error) {
	var results []CompanyCreditSummary
	err := s.DB.
		Model(&models.AgentAction{}).
		Select("companies.id AS company_id, companies.name AS company_name, SUM(agent_actions.credit_cost) AS total_credits").
		Joins("JOIN company_agents ON company_agents.id = agent_actions.agent_id").
		Joins("JOIN companies ON companies.id = company_agents.company_id").
		Where("companies.user_id = ?", userID).
		Group("companies.id, companies.name").
		Order("total_credits DESC").
		Scan(&results).Error
	return results, err
}
