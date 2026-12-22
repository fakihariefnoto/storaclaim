SHELL := /bin/bash
APP := dist/StoraClaim.app

.PHONY: build release test run app clean

build: ## Debug build
	swift build

release: ## Release build
	swift build -c release

test: ## Run tests
	swift test

run: ## Run app from terminal (development)
	swift run StoraClaimGUI

app: ## Build dist/StoraClaim.app
	./scripts/package.sh release

clean: ## Remove build artifacts
	swift package clean
	rm -rf dist
