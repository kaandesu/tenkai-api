package main

import (
	"context"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/deployer"
	"founders-toolkit-api/internal/email"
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

	if !appCfg.Deployer.Enabled {
		log.Println("deployer is disabled in config (deployer.enabled=false)")
		return
	}

	cfg, err := deployer.NewConfig(appCfg)
	if err != nil {
		log.Fatalf("failed to build deployer config: %v", err)
	}

	if cfg.CoolifyToken == "" {
		log.Fatal("COOLIFY_TOKEN env var is required")
	}
	if cfg.GiteaToken == "" {
		log.Fatal("GITEA_TOKEN env var is required")
	}

	mailer, err := email.New()
	if err != nil {
		log.Fatalf("failed to init email client: %v", err)
	}

	db := database.New()
	d := deployer.New(db, cfg, mailer)
	d.Start(context.Background())
}
