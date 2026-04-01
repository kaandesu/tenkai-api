package config

import (
	_ "embed"

	"gopkg.in/yaml.v3"
)

//go:embed agents.yaml
var agentsYAML []byte

type AgentConfig struct {
	Name      string `yaml:"name"`
	Title     string `yaml:"title"`
	Status    string `yaml:"status"`
	Cost      int    `yaml:"cost"`
	Operation string `yaml:"operation"`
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
