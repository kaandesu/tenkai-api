package config

import (
	_ "embed"

	"gopkg.in/yaml.v3"
)

//go:embed agents.yaml
var agentsYAML []byte

type AiModel struct {
	Planner  string `yaml:"planner"`
	Executor string `yaml:"executor"`
}

type MetricsConfig struct {
	Speed      int `yaml:"speed" json:"speed"`
	Quality    int `yaml:"quality" json:"quality"`
	Creativity int `yaml:"creativity" json:"creativity"`
	Autonomy   int `yaml:"autonomy" json:"autonomy"`
}

type MarketplaceConfig struct {
	Role         string        `yaml:"role" json:"role"`
	Department   string        `yaml:"department" json:"department"`
	Tier         string        `yaml:"tier" json:"tier"`
	Metrics      MetricsConfig `yaml:"metrics" json:"metrics"`
	About        string        `yaml:"about" json:"about"`
	Capabilities []string      `yaml:"capabilities" json:"capabilities"`
	Image        string        `yaml:"image" json:"image"`
	PanelImage   string        `yaml:"panel_image" json:"panel_image"`
}

type AgentConfig struct {
	ID           string            `yaml:"id"`
	Name         string            `yaml:"name"`
	Title        string            `yaml:"title"`
	Status       string            `yaml:"status"`
	Cost         int               `yaml:"cost"`
	HireCost     int               `yaml:"hire_cost"`
	Operation    string            `yaml:"operation"`
	RunsPerDay   int               `yaml:"runs_per_day"`
	SystemPrompt string            `yaml:"system_prompt"`
	Model        AiModel           `yaml:"model"`
	Marketplace  MarketplaceConfig `yaml:"marketplace"`
}

type AgentsConfig struct {
	Seed   []string      `yaml:"seed"`
	Agents []AgentConfig `yaml:"agents"`
}

func LoadAgentsConfig() (*AgentsConfig, error) {
	var cfg AgentsConfig
	if err := yaml.Unmarshal(agentsYAML, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// FindAgent looks up an agent by human-readable name. Used by existing callers
// (credits middleware, schedule, actions recording, a2a startup).
func (c *AgentsConfig) FindAgent(name string) *AgentConfig {
	for i := range c.Agents {
		if c.Agents[i].Name == name {
			return &c.Agents[i]
		}
	}
	return nil
}

// FindAgentByID looks up an agent by its slug ID (e.g. "developer-agent").
func (c *AgentsConfig) FindAgentByID(id string) *AgentConfig {
	for i := range c.Agents {
		if c.Agents[i].ID == id {
			return &c.Agents[i]
		}
	}
	return nil
}
