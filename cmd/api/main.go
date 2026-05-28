package main

import (
	"context"
	"fmt"
	"founders-toolkit-api/internal/a2a"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/server"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"
)

func main() {
	if os.Getenv("APP_ENV") == "development" {
		err := godotenv.Load()
		if err != nil {
			log.Fatalf("err loading: %v", err)
		}
	}
	if os.Getenv("OPENAIAPIKEY") == "" {
		if apiKey := os.Getenv("OPENAI_API_KEY"); apiKey != "" {
			_ = os.Setenv("OPENAIAPIKEY", apiKey)
		}
	}

	db := database.New()

	s := server.NewServer()
	srv := &http.Server{
		Addr:         "127.0.0.1:" + s.Port(),
		Handler:      s.Router(),
		ReadTimeout:  180 * time.Second,
		WriteTimeout: 20 * time.Minute,
		IdleTimeout:  time.Minute,
	}

	c := s.AgentsConfig()
	go a2a.StartOrchestrator(c.FindAgent("CEO Assistant"))
	go a2a.StartFrontendAgent(db, c.FindAgent("Developer Agent"))
	go a2a.StartSocialAgent(c.FindAgent("Social Media Agent"))
	go a2a.StartVideoAgent(c.FindAgent("Video Agent"))

	waitForPort(a2a.OrchestratorPort)
	waitForPort(a2a.FrontendAgentPort)
	waitForPort(a2a.SocialAgentPort)
	waitForPort(a2a.VideoAgentPort)

	if os.Getenv("APP_ENV") != "development" {
		srv.Addr = "0.0.0.0:" + s.Port()
	}

	done := make(chan struct{})

	go gracefulShutdown(srv, done)

	log.Printf("Starting server on %s", srv.Addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("Server error: %s", err)
	}

	<-done
	log.Println("Graceful shutdown complete.")
}

func waitForPort(port int) {
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	for {
		conn, err := net.DialTimeout("tcp", addr, time.Second)
		if err == nil && conn != nil {
			_ = conn.Close()
			log.Printf("agent ready on %s", addr)
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func gracefulShutdown(apiServer *http.Server, done chan struct{}) {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	<-ctx.Done()

	log.Println("shutting down gracefully, press Ctrl+C again to force")
	stop()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := apiServer.Shutdown(ctx); err != nil {
		log.Printf("Server forced to shutdown with error: %v", err)
	}

	log.Println("Server exiting")

	close(done)
}
