SHELL := /bin/bash
BINARY := storaclaim
PKG := ./...

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w \
	-X main.buildVersion=$(VERSION) \
	-X main.buildCommit=$(COMMIT) \
	-X main.buildDate=$(DATE)

.PHONY: build
build: ## Build the binary into ./storaclaim
	go build -trimpath -ldflags '$(LDFLAGS)' -o $(BINARY) .

.PHONY: run
run: ## Build and run the TUI
	go run .

.PHONY: test
test: ## Run unit tests (races enabled)
	go test -race -count=1 $(PKG)

.PHONY: cover
cover: ## Write coverage.txt and coverage.html
	go test -race -covermode=atomic -coverprofile=coverage.txt $(PKG)
	go tool cover -func=coverage.txt | tail -1
	go tool cover -html=coverage.txt -o coverage.html

.PHONY: lint
lint: ## Run golangci-lint
	golangci-lint run

.PHONY: fmt
fmt: ## Format all Go code
	gofmt -s -w .

.PHONY: vet
vet: ## Run go vet
	go vet $(PKG)

.PHONY: tidy
tidy: ## Tidy go.mod / go.sum
	go mod tidy

.PHONY: check
check: fmt vet lint test ## Format, vet, lint, test

.PHONY: install
install: build ## Install into /usr/local/bin
	install -m 0755 $(BINARY) /usr/local/bin/$(BINARY)

.PHONY: clean
clean: ## Remove build artifacts
	rm -rf $(BINARY) dist coverage.txt coverage.html

.PHONY: snapshot
snapshot: ## Build release artifacts into dist/ without publishing
	goreleaser release --snapshot --clean --skip=publish

.PHONY: release
release: ## Tag and release, updating the Homebrew tap; V=minor (or patch|major|1.2.3)
	./scripts/release.sh $(V)

# macOS GUI (see gui/README.md)

.PHONY: gui
gui: gui-app ## Build the macOS GUI app (alias for gui-app)

.PHONY: gui-build
gui-build: ## Build the macOS GUI (debug)
	$(MAKE) -C gui build

.PHONY: gui-test
gui-test: ## Run the macOS GUI tests
	$(MAKE) -C gui test

.PHONY: gui-run
gui-run: ## Launch the macOS GUI from source
	$(MAKE) -C gui run

.PHONY: gui-app
gui-app: ## Build gui/dist/StoraClaim.app
	$(MAKE) -C gui app

.PHONY: gui-clean
gui-clean: ## Remove macOS GUI build artifacts
	$(MAKE) -C gui clean

.PHONY: help
help: ## List targets
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) \
		| awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'
