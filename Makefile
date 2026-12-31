.PHONY: help dev-db build build-frontend build-backend lint lint-frontend lint-backend fmt fmt-check test test-backend test-frontend e2e e2e-headed dev-frontend dev-backend dev clean

help: ## Show available targets
	@grep -E '^[a-zA-Z0-9_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

GIT_VERSION := $(shell git describe --tags --always --dirty 2>/dev/null | sed 's/^v//' | sed 's/-[0-9]*-g\([a-f0-9]*\)/-dev+\1/' || echo "dev")
BUILD_DATE  := $(shell date -u +%Y-%m-%d)

# The Go code embeds this directory, so it must exist to compile.
EMBED_INDEX := internal/handler/frontend/index.html

# make dev uses its own database, new on each start. SEED=0 leaves it empty.
DEV_DB := bin/dev.db
SEED   ?= 1

build: build-frontend build-backend ## Build everything (frontend + Go binary)

build-frontend: ## Build frontend with Vite
	cd frontend && npm run build

build-backend: build-frontend ## Build Go binary with embedded frontend
	mkdir -p internal/handler/frontend
	cp -r frontend/dist/* internal/handler/frontend/
	go build -ldflags="-X 'main.Version=$(GIT_VERSION)' -X 'main.BuildDate=$(BUILD_DATE)'" -o bin/bookclub ./cmd/bookclub

lint: lint-frontend lint-backend ## Run all linters

lint-frontend: ## Run ESLint on frontend
	cd frontend && npx eslint

lint-backend: $(EMBED_INDEX) ## Run golangci-lint on Go code
	golangci-lint run ./...

fmt: ## Format all code
	gofmt -w .
	cd frontend && npx prettier --write src/

fmt-check: ## Check formatting without modifying files
	@test -z "$$(gofmt -l .)" || (echo "gofmt needed on:"; gofmt -l .; exit 1)
	cd frontend && npx prettier --check src/

test: test-backend test-frontend ## Run all tests

$(EMBED_INDEX):
	@mkdir -p $(@D)
	@echo '<!DOCTYPE html><html><body>placeholder</body></html>' > $@

test-backend: $(EMBED_INDEX) ## Run Go integration tests
	go test ./... -v

test-frontend: ## Run frontend tests (Vitest)
	cd frontend && npx vitest run --exclude 'e2e/**' --passWithNoTests

e2e: build ## Run Playwright e2e tests (builds first)
	cd frontend && npx playwright test

e2e-headed: build ## Run Playwright e2e tests with visible browser
	cd frontend && npx playwright test --headed

dev-db: $(EMBED_INDEX)
	@mkdir -p $(dir $(DEV_DB))
	@rm -f $(DEV_DB) $(DEV_DB)-wal $(DEV_DB)-shm
ifneq ($(SEED),0)
	go run ./cmd/seed -db $(DEV_DB)
endif

dev: dev-db ## Start dev servers with fresh demo data (SEED=0 for an empty database)
	@echo "Starting Go backend on :8080 and Vite on :5173..."
	@echo "  User UI:  http://localhost:5173/club/"
	@echo "  Admin UI: http://localhost:5173/club/admin/"
	@BOOKCLUB_DB_PATH=$(DEV_DB) BOOKCLUB_BASE_URL=http://localhost:5173 bash -c 'trap "kill 0" EXIT; $(MAKE) dev-backend & $(MAKE) dev-frontend & wait -n; exit 1'

dev-frontend: ## Start Vite dev server (frontend only, proxies /api to :8080)
	cd frontend && npm run dev

dev-backend: $(EMBED_INDEX) ## Start Go backend with default club secret (club)
	go run ./cmd/bookclub

clean: ## Remove build artifacts
	rm -rf bin/ internal/handler/frontend/ frontend/dist/
