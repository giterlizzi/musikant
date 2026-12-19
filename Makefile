BIN_DIR     := bin
BIN_NAME    := musikant$(shell go env GOEXE)
BUILD_DIR   := build
CGO_ENABLED := 0
PREFIX      ?= $(HOME)/.local
EXAMPLES    := $(wildcard examples/*.mus)

export CGO_ENABLED

.PHONY: all build install test vet fmt fmt-check check examples
.PHONY: install-govulncheck govulncheck install-goreleaser goreleaser-snapshot clean help

all: check build ## Check the code, then build the binary

build: ## Build the musikant binary into bin/
	go build -trimpath -o $(BIN_DIR)/$(BIN_NAME) .

install: build ## Install musikant into $(PREFIX)/bin (default ~/.local/bin)
	install -d $(DESTDIR)$(PREFIX)/bin
	install -m 0755 $(BIN_DIR)/$(BIN_NAME) $(DESTDIR)$(PREFIX)/bin/$(BIN_NAME)

test: ## Run all tests
	go test ./... -count=1

vet: ## Run go vet over the whole module
	go vet ./...

fmt: ## Format the Go code
	gofmt -w .

fmt-check: ## Fail if some Go file is not formatted
	@files=$$(gofmt -l .); if [ -n "$$files" ]; then echo "not formatted:"; echo "$$files"; exit 1; fi

check: fmt-check vet test ## Everything to run before a commit: gofmt, go vet, tests

examples: build ## Render examples/*.mus into build/examples/*.wav, to listen to
	@mkdir -p $(BUILD_DIR)/examples
	@for f in $(EXAMPLES); do \
		out=$(BUILD_DIR)/examples/$$(basename $$f .mus).wav; \
		echo "==> $$out"; \
		$(BIN_DIR)/$(BIN_NAME) -o $$out $$f || exit 1; \
	done

install-govulncheck: ## Install govulncheck if not already installed
	command -v govulncheck > /dev/null || go install golang.org/x/vuln/cmd/govulncheck@latest

govulncheck: install-govulncheck ## Scan dependencies for known vulnerabilities
	govulncheck ./...

install-goreleaser: ## Install goreleaser if not already installed
	command -v goreleaser > /dev/null || go install github.com/goreleaser/goreleaser/v2@latest

goreleaser-snapshot: install-goreleaser ## Build the release archives locally into dist/, without publishing
	goreleaser release --snapshot --clean

clean: ## Remove build artifacts (bin/, build/ and dist/)
	rm -rf $(BIN_DIR) $(BUILD_DIR) dist

help: ## Show the targets
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' Makefile | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'
