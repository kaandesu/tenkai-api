package config

import (
	_ "embed"

	"gopkg.in/yaml.v3"
)

//go:embed pages.yaml
var pagesYAML []byte

// navigateFnKey is the context key for the navigate callback.
type navigateFnKey struct{}

type pageEntry struct {
	ID          string `yaml:"id"`
	Route       string `yaml:"route"`
	Description string `yaml:"description"`
}

type pagesConfig struct {
	Pages []pageEntry `yaml:"pages"`
}

var pageRoutes map[string]string

func PageRoutes() map[string]string {
	return pageRoutes
}

func init() {
	var cfg pagesConfig
	if err := yaml.Unmarshal(pagesYAML, &cfg); err != nil {
		panic("chat: failed to parse pages.yaml: " + err.Error())
	}
	pageRoutes = make(map[string]string, len(cfg.Pages))
	for _, p := range cfg.Pages {
		pageRoutes[p.ID] = p.Route
	}
}
