package chat

import (
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"

	"github.com/nlpodyssey/openai-agents-go/agents"
)

const chatModel = "gpt-4.1-mini"

func NewChatAgent(db *database.Service, userID, companyID int64, companyName string, agentCfg *config.AgentsConfig, appCfg *config.AppConfig) *agents.Agent {
	tools := BuildChatTools(db, userID, companyID, agentCfg, appCfg)

	agent := agents.
		New("CEO Assistant Chat").
		WithInstructions(systemPrompt(companyName)).
		WithModel(chatModel).
		WithTools(tools...)

	return agent
}
