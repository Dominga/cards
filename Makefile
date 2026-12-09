# Cards developer tasks. `make help` lists them.
GO            ?= go
NPM           ?= npm
CGO_ENABLED   ?= 0
VERSION       ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS       := -s -w -X main.version=$(VERSION)

.PHONY: help
help: ## List the tasks
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[1m%-12s\033[0m %s\n", $$1, $$2}'

.PHONY: build
build: backend frontend ## Build the backend binary and the frontend bundle

.PHONY: backend
backend: ## Build backend/bin/cards (CGO_ENABLED=0 by default, so it is static)
	cd backend && CGO_ENABLED=$(CGO_ENABLED) $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o bin/cards ./cmd/cards

.PHONY: frontend
frontend: ## Build frontend/dist (installs dependencies when node_modules is missing)
	cd frontend && { [ -d node_modules ] || $(NPM) ci --no-audit --no-fund; } && $(NPM) run build

.PHONY: run
run: ## Run the backend in development mode on localhost:8620
	cd backend && CARDS_ENV=development $(GO) run ./cmd/cards serve

.PHONY: test
test: ## Run backend and frontend tests
	cd backend && $(GO) test -count=1 ./...
	cd frontend && $(NPM) test

.PHONY: lint
lint: fmt-check vet ## Check formatting, vet and frontend lint + types
	cd frontend && $(NPM) run lint && $(NPM) run typecheck

.PHONY: fmt
fmt: ## gofmt every Go file
	cd backend && gofmt -w .

.PHONY: fmt-check
fmt-check: ## Fail when a Go file is not gofmt-formatted
	@cd backend && bad="$$(gofmt -l .)" && if [ -n "$$bad" ]; then echo "gofmt needed:" >&2; echo "$$bad" >&2; exit 1; fi

.PHONY: vet
vet: ## go vet
	cd backend && $(GO) vet ./...

.PHONY: check
check: ## Everything CI runs
	./check.sh

.PHONY: clean
clean: ## Remove build artifacts and local runtime data
	rm -rf backend/bin frontend/dist frontend/dev-dist run
