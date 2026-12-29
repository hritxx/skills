.DEFAULT_GOAL := help

VERSION  := $(shell git describe --tags --always --dirty 2>/dev/null || echo unknown)
FLAGS    := -trimpath -ldflags '-s -w -X main.version=$(VERSION)'
BUILD_TO ?= bin/aside
SYSTEMS  := darwin-arm64 darwin-amd64 linux-arm64 linux-amd64

.PHONY: help install build run test test-go test-plugin check release version clean

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) \
		| awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}'

install: ## Build Aside, install it for you, and set up your coding agent (asks first)
	sh install.sh

build: ## Build the program into bin/
	CGO_ENABLED=0 go build $(FLAGS) -o $(BUILD_TO) ./cmd/aside

run: build ## Make one card for a sample request, in a temporary folder
	ASIDE_HOME=$$(mktemp -d) $(BUILD_TO) try "add a retry to the upload"

test: ## Run all tests, the Go and the plugin ones side by side
	@$(MAKE) --no-print-directory -j2 test-go test-plugin

test-go: ## Run the Go tests
	go test ./...

test-plugin: ## Run the tests of the Claude Code plugin
	claude plugin test agents/claude-code

check: ## Check format, common mistakes and the plugin's files
	test -z "$$(gofmt -l .)"
	go vet ./...
	sh -n install.sh
	claude plugin validate agents/claude-code

release: ## Build for every system into dist/, with checksums
	rm -rf dist
	@$(MAKE) --no-print-directory -j2 $(SYSTEMS:%=dist/aside-%)
	cd dist && shasum -a 256 aside-* > checksums.txt

dist/aside-%:
	CGO_ENABLED=0 GOOS=$(word 1,$(subst -, ,$*)) GOARCH=$(word 2,$(subst -, ,$*)) go build $(FLAGS) -o $@ ./cmd/aside

version: ## Print the version a build would carry
	@echo $(VERSION)

clean: ## Delete what the build made
	rm -rf bin dist
