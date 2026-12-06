# Common tasks. `make help` lists them.
.DEFAULT_GOAL := help
WEB := pnpm --dir web

.PHONY: help setup dev-server dev-web api api-check sqlc sqlc-check lint test build check e2e

help: ## List the tasks
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "}; {printf "  %-12s %s\n", $$1, $$2}'

setup: ## Install the web app's dependencies
	$(WEB) install

dev-server: ## Run the API server on :3000, reading .env if present
	set -a; [ -f .env ] && . ./.env; set +a; go run ./cmd/guanka

dev-web: ## Run the web dev server on :5173 (proxies /api to :3000)
	$(WEB) dev

api: ## After changing the API: regenerate api/openapi.yaml and the web app's types
	@tmp=$$(mktemp); \
	if go run ./cmd/guanka openapi > "$$tmp"; then \
		mv "$$tmp" api/openapi.yaml || { rm -f "$$tmp"; exit 1; }; \
	else \
		status=$$?; rm -f "$$tmp"; exit $$status; \
	fi
	$(WEB) gen:api

api-check: ## Fail if the API description or the web types do not match the code
	@yaml=$$(mktemp); ts=$$(mktemp); \
	trap 'rm -f "$$yaml" "$$ts"' EXIT; \
	go run ./cmd/guanka openapi > "$$yaml" || exit $$?; \
	diff -q "$$yaml" api/openapi.yaml >/dev/null || { echo "api/openapi.yaml is out of date; run make api"; exit 1; }; \
	pnpm --dir web exec openapi-typescript "$$(pwd)/api/openapi.yaml" -o "$$ts"; \
	diff -q "$$ts" web/src/api/schema.d.ts >/dev/null || { echo "web/src/api/schema.d.ts is out of date; run make api"; exit 1; }

sqlc: ## Regenerate database access code from the SQL
	go tool sqlc generate

sqlc-check: ## Fail if generated database code does not match the SQL on disk
	go tool sqlc diff

lint: ## Go: gofmt, vet, staticcheck. Web: types, eslint, prettier
	@files=$$(git ls-files --cached --others --exclude-standard '*.go'); \
	if [ -z "$$files" ]; then echo "git ls-files found no Go files"; exit 1; fi; \
	unformatted=$$(gofmt -l $$files); \
	if [ -n "$$unformatted" ]; then echo "Run gofmt on:"; echo "$$unformatted"; exit 1; fi
	go vet ./...
	go tool staticcheck ./...
	$(WEB) typecheck
	$(WEB) lint
	$(WEB) format:check

test: ## Go and web tests. Go tests read .env so DATABASE_URL_TEST is set.
	set -a; [ -f .env ] && . ./.env; set +a; go test ./...
	$(WEB) test

build: ## Build bin/guanka with the web app embedded
	$(WEB) build
	find internal/webui/dist -mindepth 1 ! -name .gitkeep -exec rm -rf {} +
	cp -R web/dist/. internal/webui/dist/
	CGO_ENABLED=0 go build -trimpath -o bin/guanka ./cmd/guanka

check: lint test api-check sqlc-check build ## Everything CI runs; must pass before every commit

e2e: build ## Build bin/guanka, then run the browser tests on a fresh guanka_e2e database
	$(WEB) exec playwright test
