# Simple Makefile for a Go project with multiple binaries

BINS := api scheduler

# Default target
all: build test

# Build all binaries
build:
	@echo "Building binaries..."
	@go build -o api ./cmd/api
	# @go build -o scheduler ./cmd/scheduler
	@go build -o supervisor ./cmd/supervisor
	@go build -o deployer ./cmd/deployer
	# @go build -o video-editor ./cmd/video-editor

# Run both binaries: API first, then Scheduler
run: build
	@echo "Starting API..."
	@./api &          # Run API in background
	@API_PID=$$!
	@sleep 2              # Give API a moment to start
	# @echo "Starting Scheduler..."
	# @./scheduler      # Run Scheduler in foreground
	@kill $$API_PID       # Stop API when Scheduler exits

# Run API only
run-api:
	@go run cmd/api/main.go

# Run Scheduler only
run-scheduler:
	@go run cmd/scheduler/main.go

run-deployer:
	@go run cmd/deployer/main.go

run-video-editor:
	@go run cmd/video-editor/main.go

# Create DB container
docker-run:
	@if docker compose up --build 2>/dev/null; then \
		: ; \
	else \
		echo "Falling back to Docker Compose V1"; \
		docker-compose up --build; \
	fi

# Shutdown DB container
docker-down:
	@if docker compose down 2>/dev/null; then \
		: ; \
	else \
		echo "Falling back to Docker Compose V1"; \
		docker-compose down; \
	fi

# Test the application
test:
	@echo "Testing..."
	@go test ./... -v

# Integration Tests for the application
itest:
	@echo "Running integration tests..."
	@go test ./internal/database -v

# Clean binaries
clean:
	@echo "Cleaning..."
	@rm -f $(BINS)

# Live Reload
watch:
	@if command -v air > /dev/null; then \
        air; \
        echo "Watching...";\
    else \
        read -p "Go's 'air' is not installed. Install it? [Y/n] " choice; \
        if [ "$$choice" != "n" ] && [ "$$choice" != "N" ]; then \
            go install github.com/air-verse/air@latest; \
            air; \
            echo "Watching...";\
        else \
            echo "You chose not to install air. Exiting..."; \
            exit 1; \
        fi; \
    fi

.PHONY: all build run run-api run-scheduler run-deployer test clean watch docker-run docker-down itest
