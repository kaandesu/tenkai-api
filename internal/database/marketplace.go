package database

import (
	"errors"
	"fmt"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/models"

	"gorm.io/gorm"
)

type MarketplaceAgentResponse struct {
	ID           string               `json:"id"`
	Name         string               `json:"name"`
	Title        string               `json:"title"`
	Role         string               `json:"role"`
	Department   string               `json:"department"`
	Tier         string               `json:"tier"`
	Metrics      config.MetricsConfig `json:"metrics"`
	HireCost     int                  `json:"hire_cost"`
	CostPerRun   int                  `json:"cost_per_run"`
	Image        string               `json:"image"`
	PanelImage   string               `json:"panel_image"`
	About        string               `json:"about"`
	Capabilities []string             `json:"capabilities"`
	Available    bool                 `json:"available"`
	Visible      bool                 `json:"visible"`
}

func (s *Service) GetMarketplaceAgents(agentCfg *config.AgentsConfig) ([]MarketplaceAgentResponse, error) {
	var dbAgents []models.MarketplaceAgent
	if err := s.DB.Find(&dbAgents).Error; err != nil {
		return nil, err
	}
	type dbState struct{ available, visible bool }
	stateMap := make(map[string]dbState)
	for _, a := range dbAgents {
		stateMap[a.ID] = dbState{a.Available, a.Visible}
	}
	var result []MarketplaceAgentResponse
	for _, a := range agentCfg.Agents {
		st := stateMap[a.ID]
		result = append(result, MarketplaceAgentResponse{
			ID:           a.ID,
			Name:         a.Name,
			Title:        a.Title,
			Role:         a.Marketplace.Role,
			Department:   a.Marketplace.Department,
			Tier:         a.Marketplace.Tier,
			Metrics:      a.Marketplace.Metrics,
			HireCost:     a.HireCost,
			CostPerRun:   a.Cost,
			Image:        a.Marketplace.Image,
			PanelImage:   a.Marketplace.PanelImage,
			About:        a.Marketplace.About,
			Capabilities: a.Marketplace.Capabilities,
			Available:    st.available,
			Visible:      st.visible,
		})
	}
	return result, nil
}

// ToggleMarketplaceField flips the boolean value of "available" or "visible"
// for the given agent. field must be one of "availability" or "visibility".
func (s *Service) ToggleMarketplaceField(id string, field string) error {
	var col string
	switch field {
	case "availability":
		col = "available"
	case "visibility":
		col = "visible"
	default:
		return errors.New("invalid field: must be 'availability' or 'visibility'")
	}
	result := s.DB.Exec(
		fmt.Sprintf("UPDATE marketplace_agents SET %s = NOT %s, updated_at = NOW() WHERE id = ?", col, col),
		id,
	)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (s *Service) HireAgent(userID, companyID int64, a *config.AgentConfig) (*models.CompanyAgent, error) {
	// Guard 1: agent must exist in marketplace, be visible, and be available to hire.
	var mAgent models.MarketplaceAgent
	if err := s.DB.First(&mAgent, "id = ?", a.ID).Error; err != nil {
		return nil, ErrAgentNotAvailable
	}
	if !mAgent.Visible || !mAgent.Available {
		return nil, ErrAgentNotAvailable
	}

	// Guard 2: agent must not already be on this company's team.
	var count int64
	s.DB.Model(&models.CompanyAgent{}).
		Where("user_id = ? AND company_id = ? AND name = ?", userID, companyID, a.Name).
		Count(&count)
	if count > 0 {
		return nil, ErrAlreadyHired
	}

	// Guard 3: deduct hire cost atomically.
	if a.HireCost > 0 {
		if err := s.DeductUserCredits(userID, a.HireCost); err != nil {
			return nil, ErrInsufficientCredits
		}
	}

	agent := &models.CompanyAgent{
		UserID:    userID,
		CompanyID: companyID,
		Name:      a.Name,
		Title:     a.Title,
		Status:    a.Status,
	}
	if err := s.DB.Create(agent).Error; err != nil {
		return nil, err
	}
	return agent, nil
}
