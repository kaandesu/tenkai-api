package actions

import (
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/models"
	"log"
)

// RecordAgentAction looks up the company agent by name, then writes an AgentAction
// row using the cost and operation defined in the YAML config.
// Failures are only logged — action recording should never block the calling goroutine.
func RecordAgentAction(db *database.Service, agentCfg *config.AgentsConfig, companyID int64, agentName string) {
	agentConfig := agentCfg.FindAgent(agentName)
	if agentConfig == nil {
		log.Printf("[actions] warning: no config found for agent %q", agentName)
		return
	}

	var companyAgent models.CompanyAgent
	if err := db.DB.Where("company_id = ? AND name = ?", companyID, agentName).
		First(&companyAgent).Error; err != nil {
		log.Printf("[actions] warning: could not find company agent %q for company %d: %v", agentName, companyID, err)
		return
	}

	action := &models.AgentAction{
		AgentID:    companyAgent.ID,
		Operation:  agentConfig.Operation,
		CreditCost: agentConfig.Cost,
	}
	if err := db.CreateAgentAction(action); err != nil {
		log.Printf("[actions] warning: failed to record action for agent %q: %v", agentName, err)
	}
}
