package config

import (
	_ "embed"

	"gopkg.in/yaml.v3"
)

//go:embed app.yaml
var appYAML []byte

type AppConfig struct {
	User struct {
		StartingCredits int `yaml:"starting_credits"`
	} `yaml:"user"`
	Auth struct {
		AccessTokenExpiryMinutes int `yaml:"access_token_expiry_minutes"`
		RefreshTokenExpiryDays   int `yaml:"refresh_token_expiry_days"`
	} `yaml:"auth"`
	Social struct {
		DefaultPlatform string `yaml:"default_platform"`
	} `yaml:"social"`
	Scheduler struct {
		TickIntervalSeconds int `yaml:"tick_interval_seconds"`
		JitterWindowMinutes int `yaml:"jitter_window_minutes"`
	} `yaml:"scheduler"`
	Supervisor struct {
		Enabled       bool    `yaml:"enabled"`
		WorkerCount   int     `yaml:"worker_count"`
		PollInterval  string  `yaml:"poll_interval"`
		WorkspaceDir  string  `yaml:"workspace_dir"`
		MaxAgentTurns int     `yaml:"max_agent_turns"`
		AgentTimeout  string  `yaml:"agent_timeout"`
		AgentModel    string  `yaml:"agent_model"`
		MaxBudgetUSD  float64 `yaml:"max_budget_usd"`
		AgentProvider string  `yaml:"agent_provider"`
	} `yaml:"supervisor"`
	Gitea struct {
		URL           string `yaml:"url"`
		Org           string `yaml:"org"`
		TemplateRepo  string `yaml:"template_repo"`
		TemplateOwner string `yaml:"template_owner"`
		SSHHost       string `yaml:"ssh_host"`
	} `yaml:"gitea"`
	Deployer struct {
		Enabled                bool   `yaml:"enabled"`
		WorkerCount            int    `yaml:"worker_count"`
		PollInterval           string `yaml:"poll_interval"`
		CoolifyURL             string `yaml:"coolify_url"`
		CoolifyProjectUUID     string `yaml:"coolify_project_uuid"`
		CoolifyEnvironmentUUID string `yaml:"coolify_environment_uuid"`
		CoolifyServerUUID      string `yaml:"coolify_server_uuid"`
		CoolifyPrivateKeyUUID  string `yaml:"coolify_private_key_uuid"`
		BaseDomain             string `yaml:"base_domain"`
		TemplatePort           int    `yaml:"template_port"`
	} `yaml:"deployer"`
}

func LoadAppConfig() (*AppConfig, error) {
	var cfg AppConfig
	if err := yaml.Unmarshal(appYAML, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}
