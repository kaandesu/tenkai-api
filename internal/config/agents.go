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

type AgentConfig struct {
	Name         string  `yaml:"name"`
	Title        string  `yaml:"title"`
	Status       string  `yaml:"status"`
	Cost         int     `yaml:"cost"`
	Operation    string  `yaml:"operation"`
	RunsPerDay   int     `yaml:"runs_per_day"`
	SystemPrompt string  `yaml:"system_prompt"`
	Model        AiModel `yaml:"model"`
}

type AgentsConfig struct {
	Seed struct {
		Agents []AgentConfig `yaml:"agents"`
	} `yaml:"seed"`
}

func LoadAgentsConfig() (*AgentsConfig, error) {
	var cfg AgentsConfig
	if err := yaml.Unmarshal(agentsYAML, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (c *AgentsConfig) FindAgent(name string) *AgentConfig {
	for i := range c.Seed.Agents {
		if c.Seed.Agents[i].Name == name {
			return &c.Seed.Agents[i]
		}
	}
	return nil
}
