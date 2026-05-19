package supervisor

import (
	"founders-toolkit-api/internal/config"
	"os"
	"time"
)

type Config struct {
	Enabled       bool
	WorkerCount   int
	PollInterval  time.Duration
	WorkspaceDir  string
	MaxAgentTurns int
	AgentTimeout  time.Duration
	AgentModel    string
	MaxBudgetUSD  float64
	AgentProvider string

	GiteaURL           string
	GiteaToken         string
	GiteaOrg           string
	GiteaTemplateRepo  string
	GiteaTemplateOwner string

	AnthropicAPIKey string
	OpenAIAPIKey    string

	CoolifyURL   string
	CoolifyToken string
}

func NewConfig(appCfg *config.AppConfig) (*Config, error) {
	pollInterval, err := time.ParseDuration(appCfg.Supervisor.PollInterval)
	if err != nil {
		pollInterval = 10 * time.Second
	}
	agentTimeout, err := time.ParseDuration(appCfg.Supervisor.AgentTimeout)
	if err != nil {
		agentTimeout = 2 * time.Hour
	}

	workerCount := appCfg.Supervisor.WorkerCount
	if workerCount <= 0 {
		workerCount = 1
	}

	workspaceDir := appCfg.Supervisor.WorkspaceDir
	if workspaceDir == "" {
		workspaceDir = "/workspace"
	}

	model := appCfg.Supervisor.AgentModel
	if model == "" {
		model = "claude-sonnet-4-6"
	}

	provider := appCfg.Supervisor.AgentProvider
	if provider == "" {
		provider = "claude"
	}

	return &Config{
		Enabled:            appCfg.Supervisor.Enabled,
		WorkerCount:        workerCount,
		PollInterval:       pollInterval,
		WorkspaceDir:       workspaceDir,
		MaxAgentTurns:      appCfg.Supervisor.MaxAgentTurns,
		AgentTimeout:       agentTimeout,
		AgentModel:         model,
		MaxBudgetUSD:       appCfg.Supervisor.MaxBudgetUSD,
		AgentProvider:      provider,
		GiteaURL:           appCfg.Gitea.URL,
		GiteaToken:         os.Getenv("GITEA_TOKEN"),
		GiteaOrg:           appCfg.Gitea.Org,
		GiteaTemplateRepo:  appCfg.Gitea.TemplateRepo,
		GiteaTemplateOwner: appCfg.Gitea.TemplateOwner,
		AnthropicAPIKey: os.Getenv("ANTHROPIC_API_KEY"),
		OpenAIAPIKey:    os.Getenv("OPENAI_API_KEY"),
		CoolifyURL:      appCfg.Deployer.CoolifyURL,
		CoolifyToken:    os.Getenv("COOLIFY_TOKEN"),
	}, nil
}
