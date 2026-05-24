.PHONY: build test test-race lint vet vuln sec gate run clean help

BINARY := mcp-obsidian
PKG    := ./cmd/$(BINARY)
OUT    := bin/$(BINARY)
GOFLAGS ?=

help:
	@awk 'BEGIN{FS=":.*##"} /^[a-zA-Z_-]+:.*##/{printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

build: ## Build the binary to bin/mcp-obsidian
	@mkdir -p bin
	go build $(GOFLAGS) -o $(OUT) $(PKG)

test: ## Run unit tests
	go test ./... -count=1

test-race: ## Run unit tests with the race detector
	go test ./... -race -count=1 -coverprofile=coverage.out

vet: ## Run go vet
	go vet ./...

lint: ## Run golangci-lint
	golangci-lint run

vuln: ## Run govulncheck
	govulncheck ./...

sec: vet lint vuln ## Run static + vuln checks (no tests)

gate: build vet lint test-race vuln ## Full quality gate; matches CI

run: build ## Build and run with stdio transport against $$OBSIDIAN_VAULT_PATH
	OBSIDIAN_TRANSPORT=$${OBSIDIAN_TRANSPORT:-stdio} $(OUT)

clean: ## Remove build artifacts
	rm -rf bin/ dist/ coverage.out coverage.html
