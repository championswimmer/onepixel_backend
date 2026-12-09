BINARY_NAME := "onepixel"

ARCH := $(or $(GOARCH),$(shell uname -m))
OS := $(or $(GOOS),$(shell uname))

ifneq (,$(filter $(OS),Darwin darwin MacOS macos))
	OS := darwin
else ifneq (,$(filter $(OS),Linux linux))
	OS := linux
else
	OS := windows
endif

ifeq ($(ARCH),x86_64)
	ARCH := amd64
else ifneq (,$(filter $(ARCH),aarch64 arm64))
	ARCH := arm64
else ifeq ($(ARCH),i386)
	ARCH := 386
endif

BUILDDEPS := docs

ifeq ($(DOCS),false)
	BUILDDEPS :=
endif

.PHONY: docs

docs:
	@echo "Generating swagger documentation"
	@swag init --pd -g server/server.go -d src --md src/docs -o src/docs

build: $(BUILDDEPS)
	@echo "Building $(OS) $(ARCH) binary..."
	@GOOS=$(OS) GOARCH=$(ARCH) go build $(ARGS) -o "bin/$(BINARY_NAME)" src/main.go

build_all: $(BUILDDEPS)
	@echo "Building linux amd64 binary..."
	@GOOS=linux GOARCH=amd64 go build -o "bin/$(BINARY_NAME)-linux-amd64" src/main.go
	@echo "Building darwin amd64 binary..."
	@GOOS=darwin GOARCH=amd64 go build -o "bin/$(BINARY_NAME)-darwin-amd64" src/main.go
	@echo "Building darwin arm64 binary..."
	@GOOS=darwin GOARCH=arm64 go build -o "bin/$(BINARY_NAME)-darwin-arm64" src/main.go
	@echo "Building windows amd64 binary..."
	@GOOS=windows GOARCH=amd64 go build -o "bin/$(BINARY_NAME)-windows-amd64.exe" src/main.go

test_clean:
	@echo "Cleaning test databases..."
	@rm -f app.db
	@rm -f events.db
	@rm -f events.db.wal

test_unit: test_clean
	@echo "Cleaning test results..."
	@rm -f coverage.unit.out
	@echo "Running unit tests..."
	@@GOOS=$(OS) GOARCH=$(ARCH) ENV=test go test -count 1 -timeout 90s -race -coverprofile=coverage.unit.out -covermode=atomic -v -coverpkg=./src/...  ./src/...

test_e2e: test_clean
	@echo "Cleaning test results..."
	@rm -f coverage.e2e.out
	@echo "Running end-to-end tests..."
	@@GOOS=$(OS) GOARCH=$(ARCH) ENV=test go test -count 1 -timeout 90s -race -coverprofile=coverage.e2e.out -covermode=atomic -v -coverpkg=./src/...  ./tests/...

test: test_unit test_e2e

clean:
	@echo "Cleaning..."
	@go clean
	@rm -rf bin/*
	@rm -rf dist/cli

run: build
	@echo "Running..."
	@./bin/$(BINARY_NAME)

CLI_BINARY_NAME := "onepixel"
CLI_VERSION ?= dev
CLI_COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
CLI_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
CLI_EXT := $(if $(filter windows,$(OS)),.exe,)
CLI_LDFLAGS := -s -w -X onepixel_backend/cli/internal/version.Version=$(CLI_VERSION) -X onepixel_backend/cli/internal/version.Commit=$(CLI_COMMIT) -X onepixel_backend/cli/internal/version.Date=$(CLI_DATE)

build_cli:
	@echo "Building $(OS) $(ARCH) CLI binary..."
	@mkdir -p bin
	@CGO_ENABLED=0 GOOS=$(OS) GOARCH=$(ARCH) go build -trimpath -ldflags "$(CLI_LDFLAGS)" -o "bin/$(CLI_BINARY_NAME)-cli$(CLI_EXT)" ./cli

build_cli_all:
	@VERSION="$(CLI_VERSION)" COMMIT="$(CLI_COMMIT)" DATE="$(CLI_DATE)" ./scripts/build_cli_release.sh

test_cli:
	@echo "Running CLI tests..."
	@go test -count 1 -timeout 90s -race -v ./common/... ./cli/...
