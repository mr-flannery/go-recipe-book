.PHONY: assets dev run build test test-unit test-integration test-coverage test-browser test-browser-full test-browser-medium test-browser-minimal test-browser-ui test-browser-full-ui clean db-start db-connect migrate ci-local qr graph callgraph help

help:
	@echo "Available commands:"
	@echo "  make assets               - Copy the browser libraries from npm to src/static/npm"
	@echo "  make dev                  - Start development server with hot reload"
	@echo "  make run                  - Run the server directly (no hot reload)"
	@echo "  make build                - Build the binary to bin/app"
	@echo "  make test                 - Run all tests"
	@echo "  make test-unit            - Run unit tests only (fast, no Docker)"
	@echo "  make test-integration     - Run integration tests (requires Docker)"
	@echo "  make test-coverage        - Run all tests with coverage report"
	@echo "  make test-browser         - Run browser tests headless, minimal mode (requires server running)"
	@echo "  make test-browser-full    - Run browser tests: all browsers + mobile viewports"
	@echo "  make test-browser-medium  - Run browser tests: chromium desktop + mobile viewports"
	@echo "  make test-browser-minimal - Run browser tests: chromium desktop only"
	@echo "  make test-browser-ui      - Run browser tests with UI (requires server running)"
	@echo "  make test-browser-full-ui    - Run browser tests: all browsers + mobile viewports with UI"
	@echo "  make clean                - Remove build artifacts"
	@echo "  make db-connect           - Connect to development database with psql"
	@echo "  make migrate              - Run database migrations"
	@echo "  make ci-local             - Run GitHub Actions CI pipeline locally using act"
	@echo "  make qr                   - Show QR code to access server from mobile"
	@echo "  make graph                - Draw which packages import each other (requires Graphviz)"
	@echo "  make callgraph PKG=recipes - Draw the calls from and to a package below src (requires a C compiler)"

assets: src/static/npm

src/static/npm: src/frontend/package.json src/frontend/package-lock.json src/frontend/copy-assets.mjs
	cd src/frontend && npm ci --ignore-scripts && node copy-assets.mjs
	@touch $@

dev: assets
	air

run: assets
	go run ./src/main.go

build:
	@mkdir -p bin
	go build -o bin/app ./src/main.go

test:
	go test ./...

test-unit:
	go test -short ./...

test-integration:
	go test -v -run "Integration" ./...

test-coverage:
	go test -coverprofile=coverage.out -covermode=atomic ./...
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report generated: coverage.html"

db-start:
	docker compose --profile dev up

db-connect:
	docker compose exec db psql -U recipeuser -d recipebook

clean:
	rm -rf bin/ src/tmp/

migrate:
	go run ./src/main.go migrate

test-browser: test-browser-minimal

test-browser-full:
	cd browser-tests && BROWSER_TEST_MODE=full npx playwright test

test-browser-medium:
	cd browser-tests && BROWSER_TEST_MODE=medium npx playwright test

test-browser-minimal:
	cd browser-tests && BROWSER_TEST_MODE=minimal npx playwright test

test-browser-ui:
	cd browser-tests && npx playwright test --ui

test-browser-full-ui:
	cd browser-tests && BROWSER_TEST_MODE=full npx playwright test --ui

ci-local:
	@if ! command -v act >/dev/null 2>&1; then \
		echo "Error: 'act' is not installed. Install it with:"; \
		echo "  brew install act    (macOS)"; \
		echo "  or see https://github.com/nektos/act#installation"; \
		exit 1; \
	fi
	@if [ ! -f .secrets ]; then \
		echo "Error: .secrets file not found. Copy .secrets.example to .secrets and fill in values."; \
		exit 1; \
	fi
	@mkdir -p .act-artifacts
	act --secret-file .secrets --artifact-server-path .act-artifacts

qr:
	@go run ./cmd/qr

MODULE = github.com/mr-flannery/go-recipe-book

graph:
	@if ! command -v dot >/dev/null 2>&1; then \
		echo "Error: Graphviz is not installed. Install it with:"; \
		echo "  brew install graphviz        (macOS)"; \
		echo "  sudo apt install graphviz    (Debian, Ubuntu)"; \
		exit 1; \
	fi
	@mkdir -p bin/graphs
	go tool goda graph -short -cluster "$(MODULE)/src/... - $(MODULE)/src/testutil - $(MODULE)/src/adapters/fakes" > bin/graphs/packages.dot
	dot -Tsvg -o bin/graphs/packages.svg bin/graphs/packages.dot

PKG ?= recipes
callgraph:
	@mkdir -p bin/graphs
	go tool go-callvis -format svg -file bin/graphs/calls-$(subst /,-,$(PKG)) -focus $(MODULE)/src/$(PKG) -limit $(MODULE)/src -group pkg -nostd ./src
