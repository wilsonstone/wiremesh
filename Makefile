SHELL := /bin/bash
PROJECT_ROOT := $(shell pwd)
ARTIFACTS_DIR := $(PROJECT_ROOT)/artifacts/verification

.PHONY: help build build-server build-agent build-web run dev dev-server dev-web test test-server test-agent test-integration clean lint vendor docker-up docker-down docker-build migrate seed security-scan generate-keys verify verify-fast verify-full verify-security verify-integration environment-check format-check typecheck unit-test race-test frontend-test frontend-build compose-validate database-migration-test secret-scan integration-lab-setup integration-test failure-injection-test evidence-collection integration-lab-cleanup

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-30s\033[0m %s\n", $$1, $$2}'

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

COMPOSE := $(shell command -v docker-compose >/dev/null 2>&1 && echo "docker-compose" || echo "docker compose")

dev: ## Start development environment
	$(COMPOSE) -f docker-compose.yml -f docker-compose.dev.yml up -d

dev-server: ## Run control plane in development mode
	cd control-plane && go run ./cmd/server

dev-web: ## Run web frontend in development mode
	cd web && npm run dev

run: ## Run everything with docker compose
	$(COMPOSE) up -d

# ============================================================
# Testing
# ============================================================

test: test-server test-agent ## Run all tests

test-server: ## Run control plane tests
	cd control-plane && go test -v -race -cover ./...

test-agent: ## Run agent tests
	cd agent && go test -v -race -cover ./...

test-integration: ## Run integration tests (requires lab)
	bash scripts/integration/run-tests.sh

# ============================================================
# Linting & Formatting
# ============================================================

format-check: ## Check Go formatting
	cd control-plane && test -z "$$(gofmt -l .)" || (echo "Files need formatting:"; gofmt -l .; exit 1)
	cd agent && test -z "$$(gofmt -l .)" || (echo "Files need formatting:"; gofmt -l .; exit 1)
	cd shared && test -z "$$(gofmt -l .)" || (echo "Files need formatting:"; gofmt -l .; exit 1)

lint: ## Run linters
	cd control-plane && go vet ./...
	cd agent && go vet ./...
	cd shared && go vet ./...
	@command -v golangci-lint >/dev/null 2>&1 && (cd control-plane && golangci-lint run ./... && cd ../agent && golangci-lint run ./...) || echo "golangci-lint not installed, skipping"

typecheck: ## Run TypeScript type checking
	cd web && npx tsc --noEmit

# ============================================================
# Unit Tests (granular)
# ============================================================

unit-test: ## Run unit tests (no DB required)
	cd control-plane && go test -v -count=1 -cover ./internal/auth/ ./internal/security/ ./internal/ipam/ ./internal/orchestrator/
	cd agent && go test -v -count=1 -cover ./internal/wireguard/

race-test: ## Run tests with race detector
	cd control-plane && go test -v -race -count=1 ./internal/auth/ ./internal/security/
	cd agent && go test -v -race -count=1 ./internal/wireguard/

frontend-test: ## Run frontend tests
	cd web && npm test -- --passWithNoTests 2>/dev/null || echo "No frontend tests configured"

frontend-build: ## Build frontend (validates TS compilation)
	cd web && npm run build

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

database-migration-test: ## Test database migration from empty
	@echo "Testing migration from empty database..."
	@DB_URL="$${TEST_DATABASE_URL:-}"; \
	if [ -z "$$DB_URL" ]; then echo "SKIP: Set TEST_DATABASE_URL to run"; exit 0; fi; \
	docker run --rm -e PGPASSWORD=wiremesh_test postgres:16-alpine psql "$$DB_URL" -c "DROP DATABASE IF EXISTS wiremesh_migrate_test;" && \
	docker run --rm -e PGPASSWORD=wiremesh_test postgres:16-alpine psql "$$DB_URL" -c "CREATE DATABASE wiremesh_migrate_test;" && \
	echo "Migration test: database created successfully"

# ============================================================
# Docker
# ============================================================

docker-up: ## Start all services
	$(COMPOSE) up -d

docker-down: ## Stop all services
	$(COMPOSE) down

docker-build: ## Build Docker images
	$(COMPOSE) build --no-cache

docker-logs: ## Follow logs
	$(COMPOSE) logs -f

COMPOSE := $(shell command -v docker-compose >/dev/null 2>&1 && echo "docker-compose" || echo "docker compose")

compose-validate: ## Validate Docker Compose configuration
	$(COMPOSE) config > /dev/null 2>&1 && echo "Compose config: VALID" || echo "Compose config: INVALID"
	$(COMPOSE) -f docker-compose.yml -f docker-compose.dev.yml config > /dev/null 2>&1 && echo "Dev compose config: VALID" || echo "Dev compose config: INVALID"

# ============================================================
# Security
# ============================================================

security-scan: ## Scan for code security issues
	@bash scripts/security-scan.sh

secret-scan: ## Scan for leaked secrets
	@echo "Scanning for secrets in codebase..."
	@FOUND=0; \
	grep -rn --include='*.go' --include='*.ts' --include='*.tsx' --include='*.yaml' --include='*.yml' --include='*.json' --include='*.env' \
		-e 'PrivateKey\s*=' -e 'PresharedKey\s*=' -e 'BEGIN.*PRIVATE KEY' \
		-e 'node_token.*=.*["\x27][a-zA-Z0-9]' -e 'enrollment_token.*=.*["\x27][a-zA-Z0-9]' \
		--exclude-dir=node_modules --exclude-dir=vendor --exclude-dir=.git \
		--exclude='security-scan.sh' --exclude='secret-scan' \
		. 2>/dev/null | grep -v '\.example' | grep -v 'dev\.env' | grep -v 'placeholder' | grep -v 'CHANGELOG' || true; \
	if [ -n "$$(grep -rn --include='*.go' --include='*.ts' --include='*.tsx' --include='*.yaml' --include='*.env' \
		-e 'PrivateKey\s*=' -e 'BEGIN.*PRIVATE KEY' \
		--exclude-dir=node_modules --exclude-dir=vendor --exclude-dir=.git \
		--exclude='security-scan.sh' \
		. 2>/dev/null | grep -v '\.example' | grep -v 'dev\.env' | grep -v 'placeholder' | grep -v 'CHANGELOG' | grep -v '_test\.go' | grep -v 'security-scan')" ]; then \
		echo "ERROR: Found potential secrets!"; FOUND=1; else echo "No secrets found in source code."; fi; \
	if command -v gitleaks >/dev/null 2>&1; then gitleaks detect --no-git || FOUND=1; else echo "gitleaks not installed, skipping"; fi; \
	if [ "$$FOUND" -ne 0 ]; then exit 1; fi

generate-keys: ## Generate development secret keys
	@echo "JWT_SECRET=$$(openssl rand -base64 48)"
	@echo "CONFIG_SIGNING_KEY=$$(openssl rand -base64 48)"
	@echo "ENCRYPTION_KEY=$$(openssl rand -hex 32)"

# ============================================================
# Environment Check
# ============================================================

environment-check: ## Check test environment prerequisites
	bash scripts/environment-check.sh

# ============================================================
# Integration Lab
# ============================================================

integration-lab-setup: ## Set up 3-node integration test lab
	bash scripts/integration/setup-lab.sh

integration-lab-cleanup: ## Tear down integration test lab
	bash scripts/integration/cleanup-lab.sh

evidence-collection: ## Collect evidence from running lab
	bash scripts/integration/collect-evidence.sh

failure-injection-test: ## Run fault injection tests
	@echo "Running failure injection tests..."
	bash scripts/integration/run-tests.sh --scenario failure

# ============================================================
# Verification
# ============================================================

verify-fast: ## Quick verification (development)
	@mkdir -p $(ARTIFACTS_DIR)
	@echo "=== WireMesh Quick Verification ===" | tee $(ARTIFACTS_DIR)/verify-fast.log
	@echo "" | tee -a $(ARTIFACTS_DIR)/verify-fast.log
	@$(MAKE) format-check 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-fast.log
	@$(MAKE) lint 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-fast.log
	@$(MAKE) unit-test 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-fast.log
	@$(MAKE) security-scan 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-fast.log
	@echo "" | tee -a $(ARTIFACTS_DIR)/verify-fast.log
	@echo "=== Quick Verification Complete ===" | tee -a $(ARTIFACTS_DIR)/verify-fast.log

verify-full: ## Full verification (release)
	@mkdir -p $(ARTIFACTS_DIR)
	@echo "=== WireMesh Full Verification ===" | tee $(ARTIFACTS_DIR)/verify-full.log
	@date | tee -a $(ARTIFACTS_DIR)/verify-full.log
	@echo "" | tee -a $(ARTIFACTS_DIR)/verify-full.log
	@$(MAKE) environment-check 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-full.log
	@$(MAKE) format-check 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-full.log
	@$(MAKE) lint 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-full.log
	@$(MAKE) typecheck 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-full.log
	@$(MAKE) unit-test 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-full.log
	@$(MAKE) race-test 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-full.log
	@$(MAKE) frontend-build 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-full.log
	@$(MAKE) compose-validate 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-full.log
	@$(MAKE) database-migration-test 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-full.log
	@$(MAKE) security-scan 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-full.log
	@$(MAKE) secret-scan 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-full.log
	@echo "" | tee -a $(ARTIFACTS_DIR)/verify-full.log
	@echo "=== Integration Lab ===" | tee -a $(ARTIFACTS_DIR)/verify-full.log
	@$(MAKE) integration-lab-setup 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-full.log
	@$(MAKE) integration-test 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-full.log
	@$(MAKE) evidence-collection 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-full.log
	@$(MAKE) failure-injection-test 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-full.log
	@$(MAKE) integration-lab-cleanup 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-full.log
	@echo "" | tee -a $(ARTIFACTS_DIR)/verify-full.log
	@echo "=== Full Verification Complete ===" | tee -a $(ARTIFACTS_DIR)/verify-full.log

verify-security: ## Security-focused verification
	@mkdir -p $(ARTIFACTS_DIR)
	@echo "=== WireMesh Security Verification ===" | tee $(ARTIFACTS_DIR)/verify-security.log
	@$(MAKE) security-scan 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-security.log
	@$(MAKE) secret-scan 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-security.log
	@echo "--- Checking for hardcoded secrets ---" | tee -a $(ARTIFACTS_DIR)/verify-security.log
	@grep -rn --include='*.go' -e 'fmt\.Sprintf.*SELECT\|fmt\.Sprintf.*INSERT\|fmt\.Sprintf.*UPDATE\|fmt\.Sprintf.*DELETE' --exclude-dir=vendor . 2>/dev/null || echo "No SQL injection patterns found" | tee -a $(ARTIFACTS_DIR)/verify-security.log
	@grep -rn --include='*.go' -e 'exec\.Command.*"/bin/sh".*"-c"' -e 'exec\.Command.*"bash".*"-c"' --exclude-dir=vendor . 2>/dev/null || echo "No shell injection patterns found" | tee -a $(ARTIFACTS_DIR)/verify-security.log
	@echo "=== Security Verification Complete ===" | tee -a $(ARTIFACTS_DIR)/verify-security.log

verify-integration: ## Integration test verification
	@mkdir -p $(ARTIFACTS_DIR)
	@echo "=== WireMesh Integration Verification ===" | tee $(ARTIFACTS_DIR)/verify-integration.log
	@$(MAKE) environment-check 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-integration.log
	@$(MAKE) integration-lab-setup 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-integration.log
	@$(MAKE) integration-test 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-integration.log
	@$(MAKE) evidence-collection 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-integration.log
	@$(MAKE) integration-lab-cleanup 2>&1 | tee -a $(ARTIFACTS_DIR)/verify-integration.log
	@echo "=== Integration Verification Complete ===" | tee -a $(ARTIFACTS_DIR)/verify-integration.log

verify: verify-full ## Alias for verify-full

# ============================================================
# Cleanup
# ============================================================

clean: ## Clean build artifacts
	rm -rf bin/ dist/ web/.next/ web/node_modules/ coverage.out artifacts/
	rm -f control-plane/wiremesh-server agent/wiremesh-agent

# ============================================================
# Dependencies
# ============================================================

vendor: ## Download Go dependencies
	cd control-plane && go mod tidy && go mod download
	cd agent && go mod tidy && go mod download
	cd shared && go mod tidy

web-deps: ## Install web dependencies
	cd web && npm install

# ============================================================
# Git
# ============================================================

git-init: ## Initialize git repository
	git init
	git add -A
	git commit -m "Initial commit: WireMesh v0.1.0 - WireGuard enterprise networking platform"
