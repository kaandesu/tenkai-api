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
}

func LoadAppConfig() (*AppConfig, error) {
	var cfg AppConfig
	if err := yaml.Unmarshal(appYAML, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}
