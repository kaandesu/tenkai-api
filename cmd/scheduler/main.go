package main

import (
	"context"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/scheduler"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-co-op/gocron/v2"
	"github.com/joho/godotenv"
)

func main() {
	if os.Getenv("APP_ENV") == "development" {
		if err := godotenv.Load(); err != nil {
			log.Printf("[scheduler] warning: .env not loaded: %v", err)
		}
	}

	db := database.New()

	appCfg, err := config.LoadAppConfig()
	if err != nil {
		log.Fatalf("[scheduler] failed to load app config: %v", err)
	}

	agentCfg, err := config.LoadAgentsConfig()
	if err != nil {
		log.Fatalf("[scheduler] failed to load agents config: %v", err)
	}

	apiBaseURL := os.Getenv("SCHEDULER_API_URL")
	if apiBaseURL == "" {
		apiBaseURL = "http://localhost:8313"
	}

	secret := os.Getenv("SCHEDULER_SECRET")
	if secret == "" {
		log.Println("[scheduler] warning: SCHEDULER_SECRET is not set")
	}

	sched := scheduler.New(db, agentCfg, appCfg, apiBaseURL, secret)

	tickInterval := time.Duration(appCfg.Scheduler.TickIntervalSeconds) * time.Second
	if tickInterval <= 0 {
		tickInterval = 60 * time.Second
	}

	s, err := gocron.NewScheduler()
	if err != nil {
		log.Fatalf("[scheduler] failed to create gocron scheduler: %v", err)
	}

	_, err = s.NewJob(
		gocron.DurationJob(tickInterval),
		gocron.NewTask(sched.Tick),
	)
	if err != nil {
		log.Fatalf("[scheduler] failed to create tick job: %v", err)
	}

	s.Start()
	log.Printf("[scheduler] started — tick every %s", tickInterval)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()

	if err := s.Shutdown(); err != nil {
		log.Printf("[scheduler] shutdown error: %v", err)
	}
	log.Println("[scheduler] stopped")
}
