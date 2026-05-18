package main

import (
	"context"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/supervisor"
	"log"
	"os"

	"github.com/joho/godotenv"
)

func main() {
	if os.Getenv("APP_ENV") != "production" {
		_ = godotenv.Load()
	}

	appCfg, err := config.LoadAppConfig()
	if err != nil {
		log.Fatalf("failed to load app config: %v", err)
	}

	if !appCfg.Supervisor.Enabled {
		log.Println("supervisor is disabled in config (supervisor.enabled=false)")
		return
	}

	cfg, err := supervisor.NewConfig(appCfg)
	if err != nil {
		log.Fatalf("failed to build supervisor config: %v", err)
	}

	if cfg.GiteaToken == "" {
		log.Fatal("GITEA_TOKEN env var is required")
	}
	switch cfg.AgentProvider {
	case "codex":
		if cfg.OpenAIAPIKey == "" {
			log.Fatal("OPENAI_API_KEY env var is required when agent_provider=codex")
		}
		log.Printf("[supervisor] agent_provider=codex key=sk-...%s", cfg.OpenAIAPIKey[max(0, len(cfg.OpenAIAPIKey)-4):])
	default:
		if cfg.AnthropicAPIKey == "" {
			log.Fatal("ANTHROPIC_API_KEY env var is required when agent_provider=claude")
		}
		log.Printf("[supervisor] agent_provider=claude key present=%v", cfg.AnthropicAPIKey != "")
	}

	db := database.New()
	sv := supervisor.New(db, cfg)
	sv.Start(context.Background())
}
