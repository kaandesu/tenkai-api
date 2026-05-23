package email

import (
	"embed"
	"fmt"
	"html/template"
	"strings"

	"gopkg.in/yaml.v3"
)

//go:embed templates/*.html emails.yaml
var templateFS embed.FS

type templateConfig struct {
	Subject      string `yaml:"subject"`
	TemplateFile string `yaml:"template_file"`
}

type emailsConfig struct {
	From                string                    `yaml:"from"`
	LowCreditsThreshold int                       `yaml:"low_credits_threshold"`
	Templates           map[string]templateConfig `yaml:"templates"`
}

// loadConfig reads config/emails.yaml, parses all templates, and returns:
//   - the raw config
//   - a map of template name → parsed *template.Template (subject + body in one set)
//   - a map of template name → the html base filename (body template name inside the set)
func loadConfig() (*emailsConfig, map[string]*template.Template, map[string]string, error) {
	data, err := templateFS.ReadFile("emails.yaml")
	if err != nil {
		return nil, nil, nil, fmt.Errorf("read emails.yaml: %w", err)
	}

	var cfg emailsConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, nil, nil, fmt.Errorf("parse emails.yaml: %w", err)
	}

	tmpls := make(map[string]*template.Template, len(cfg.Templates))
	bodyNames := make(map[string]string, len(cfg.Templates))

	for name, tc := range cfg.Templates {
		subjectTpl, err := template.New(name + "_subject").Parse(tc.Subject)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("parse subject template %q: %w", name, err)
		}
		// ParseFS registers templates under their base filename (e.g. "mvp_deployed.html")
		bodyTpl, err := template.Must(subjectTpl.Clone()).ParseFS(templateFS, tc.TemplateFile)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("parse body template %q (%s): %w", name, tc.TemplateFile, err)
		}
		tmpls[name] = bodyTpl
		bodyNames[name] = strings.TrimPrefix(tc.TemplateFile, "templates/")
	}

	return &cfg, tmpls, bodyNames, nil
}
