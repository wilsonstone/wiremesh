SHELL := /bin/bash

.PHONY: help build build-server build-agent build-web run dev dev-server dev-web test test-server test-agent test-integration clean lint vendor docker-up docker-down docker-build migrate seed security-scan generate-keys

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'

# ============================================================
# Build
# ============================================================

build: build-server build-agent build-web ## Build all components

build-server: ## Build control plane server
	cd control-plane && go build -o ../bin/wiremesh-server ./cmd/server

build-agent: ## Build node agent
	cd agent && go build -o ../bin/wiremesh-agent ./cmd/agent

build-web: ## Build web frontend
	cd web && npm run build

# ============================================================
# Development
# ============================================================

dev: ## Start development environment
	docker compose -f docker-compose.yml -f docker-compose.dev.yml up -d

dev-server: ## Run control plane in development mode
	cd control-plane && go run ./cmd/server

dev-web: ## Run web frontend in development mode
	cd web && npm run dev

run: ## Run everything with docker compose
	docker compose up -d

# ============================================================
# Testing
# ============================================================

test: test-server test-agent ## Run all tests

test-server: ## Run control plane tests
	cd control-plane && go test -v -race -cover ./...

test-agent: ## Run agent tests
	cd agent && go test -v -race -cover ./...

test-integration: ## Run integration tests
	cd control-plane && go test -v -tags=integration ./tests/...

# ============================================================
# Linting
# ============================================================

lint: ## Run linters
	cd control-plane && go vet ./...
	cd agent && go vet ./...
	@command -v golangci-lint >/dev/null 2>&1 && (cd control-plane && golangci-lint run ./... && cd ../agent && golangci-lint run ./...) || echo "golangci-lint not installed, skipping"

# ============================================================
# Database
# ============================================================

migrate: ## Run database migrations
	@echo "Migrations are applied automatically on server startup."

migrate-create: ## Create a new migration: make migrate-create name=add_column
	@if [ -z "$(name)" ]; then echo "Usage: make migrate-create name=migration_name"; exit 1; fi
	@TS=$$(date +%Y%m%d%H%M%S); \
	cp control-plane/migrations/template.sql control-plane/migrations/$${TS}_$(name).sql; \
	echo "Created migration: control-plane/migrations/$${TS}_$(name).sql"

seed: ## Seed initial data
	@echo "Seeding initial admin user..."
	./bin/wiremesh-server seed

# ============================================================
# Docker
# ============================================================

docker-up: ## Start all services
	docker compose up -d

docker-down: ## Stop all services
	docker compose down

docker-build: ## Build Docker images
	docker compose build

docker-logs: ## Follow logs
	docker compose logs -f

# ============================================================
# Security
# ============================================================

security-scan: ## Scan for sensitive information in codebase
	@bash scripts/security-scan.sh

generate-keys: ## Generate development secret keys
	@echo "JWT_SECRET=$$(openssl rand -base64 48)"
	@echo "CONFIG_SIGNING_KEY=$$(openssl rand -base64 48)"
	@echo "ENCRYPTION_KEY=$$(openssl rand -hex 32)"

# ============================================================
# Cleanup
# ============================================================

clean: ## Clean build artifacts
	rm -rf bin/ dist/ web/.next/ web/node_modules/ coverage.out
	rm -f control-plane/wiremesh-server agent/wiremesh-agent

# ============================================================
# Dependencies
# ============================================================

vendor: ## Download Go dependencies
	cd control-plane && go mod tidy && go mod download
	cd agent && go mod tidy && go mod download

web-deps: ## Install web dependencies
	cd web && npm install

# ============================================================
# Git
# ============================================================

git-init: ## Initialize git repository
	git init
	git add -A
	git commit -m "Initial commit: WireMesh v0.1.0 - WireGuard enterprise networking platform"
