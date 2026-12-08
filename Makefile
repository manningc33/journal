BINARY := journal
PKG := github.com/manningc33/journal
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -ldflags "-X $(PKG)/internal/cli.Version=$(VERSION)"

# Tool versions. CI reads the same .golangci-lint-version file.
GOLANGCI_VERSION := $(shell cat .golangci-lint-version)
GOVULNCHECK_VERSION := v1.10.0

.PHONY: all check build install test test-race cover fmt fmt-check vet lint tidy tidy-check vuln docs tools clean help

all: fmt check ## Format, then run every check

check: fmt-check lint vet tidy-check test-race build vuln ## Run everything CI runs

build: ## Build the journal binary into ./bin
	go build $(LDFLAGS) -o bin/$(BINARY) ./cmd/journal

install: ## Install the journal binary to GOBIN
	go install $(LDFLAGS) ./cmd/journal

test: ## Run unit tests
	go test ./...

test-race: ## Run tests with the race detector
	go test -race ./...

cover: ## Run tests and print the coverage report
	go test -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out

fmt: golangci-lint ## Format all Go source (gofumpt + goimports)
	golangci-lint fmt

fmt-check: golangci-lint ## Fail if any Go source is unformatted
	golangci-lint fmt --diff

vet: ## Run go vet
	go vet ./...

lint: golangci-lint ## Run golangci-lint
	golangci-lint run

tidy: ## Tidy module dependencies
	go mod tidy

tidy-check: ## Fail if go.mod or go.sum need tidying
	go mod tidy -diff

vuln: ## Scan for known vulnerabilities
	go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

docs: ## Regenerate the CLI reference (docs/cli) and man pages (bin/man)
	go run ./internal/tools/gendocs -md docs/cli -man bin/man

tools: ## Install the pinned golangci-lint
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_VERSION)

clean: ## Remove build artifacts
	rm -rf bin coverage.out

help: ## List targets
	@grep -hE '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) | awk -F ':.*## ' '{printf "  %-12s %s\n", $$1, $$2}'

# Fails when golangci-lint is missing or is not the pinned version.
.PHONY: golangci-lint
golangci-lint:
	@command -v golangci-lint >/dev/null 2>&1 || { echo "golangci-lint not installed; run 'make tools'"; exit 1; }
	@have="v$$(golangci-lint version --short)"; [ "$$have" = "$(GOLANGCI_VERSION)" ] || { echo "golangci-lint $$have installed, want $(GOLANGCI_VERSION); run 'make tools'"; exit 1; }
