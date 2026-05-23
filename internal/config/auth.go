package config

import (
	_ "embed"

	"gopkg.in/yaml.v3"
)

//go:embed auth.yaml
var authYAML []byte

type AuthConfig struct {
	Providers struct {
		Custom struct {
			Enabled bool   `yaml:"enabled"`
			Label   string `yaml:"label"`
		} `yaml:"custom"`
		Google struct {
			Enabled          bool   `yaml:"enabled"`
			Label            string `yaml:"label"`
			RedirectEndpoint string `yaml:"redirect_endpoint"`
		} `yaml:"google"`
	} `yaml:"providers"`
	FrontendCallbackURL string `yaml:"frontend_callback_url"`
}

func LoadAuthConfig() (*AuthConfig, error) {
	var cfg AuthConfig
	if err := yaml.Unmarshal(authYAML, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}
