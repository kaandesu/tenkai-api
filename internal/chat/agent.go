package chat

import (
	"fmt"

	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"

	"github.com/nlpodyssey/openai-agents-go/agents"
)

const chatModel = "gpt-4.1-mini"

func NewChatAgent(db *database.Service, userID, companyID int64, companyName string, agentCfg *config.AgentsConfig, appCfg *config.AppConfig) *agents.Agent {
	tools := BuildChatTools(db, userID, companyID, agentCfg, appCfg)
	// Tenkai project-management tools (import/deploy/env/add-ons/destroy) — user-scoped.
	tools = append(tools, BuildTenkaiTools(db, userID, appCfg)...)

	// Pull the founder's name from the company doc so the assistant can address
	// them how they want to be called.
	var founderName string
	if doc, err := db.GetCompanyDoc(fmt.Sprintf("%d", companyID), userID); err == nil {
		founderName = doc.UserName
	}

	agent := agents.
		New("CEO Assistant Chat").
		WithInstructions(systemPrompt(companyName, founderName)).
		WithModel(chatModel).
		WithTools(tools...)

	return agent
}
