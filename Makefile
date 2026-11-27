# Common tasks. `make help` lists them.
.DEFAULT_GOAL := help
WEB := pnpm --dir web

.PHONY: help setup dev-server dev-web api api-check sqlc sqlc-check lint test build check

help: ## List the tasks
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "}; {printf "  %-12s %s\n", $$1, $$2}'

setup: ## Install the web app's dependencies
	$(WEB) install

dev-server: ## Run the API server on :3000, reading .env if present
	set -a; [ -f .env ] && . ./.env; set +a; go run ./cmd/guanka

dev-web: ## Run the web dev server on :5173 (proxies /api to :3000)
	$(WEB) dev

api: ## After changing the API: regenerate api/openapi.yaml and the web app's types
	go run ./cmd/guanka openapi > api/openapi.yaml
	$(WEB) gen:api

api-check: api ## Fail if the API description or the web types were not regenerated
	git diff --exit-code -- api/openapi.yaml web/src/api/schema.d.ts

sqlc: ## Regenerate database access code from the SQL
	go tool sqlc generate

sqlc-check: sqlc ## Fail if the generated database code was not regenerated
	git diff --exit-code -- internal/store/storedb

lint: ## Go: gofmt, vet, staticcheck. Web: types, eslint, prettier
	@test -z "$$(gofmt -l .)" || { echo "Run gofmt on:"; gofmt -l .; exit 1; }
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
