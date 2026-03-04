.PHONY: build test lint clean help

## Build (vet + compile)
build:
	go vet ./...
	go build ./...
	@echo "Build OK"

## Run tests
test:
	go test -v ./...

## Run tests with race detector
test-race:
	go test -race ./...

## Lint with staticcheck
lint:
	go vet ./...
	@command -v staticcheck >/dev/null 2>&1 && staticcheck ./... || echo "staticcheck not installed — run: go install honnef.co/go/tools/cmd/staticcheck@latest"

## Remove build artifacts
clean:
	rm -rf bin/ dist/

## Show help
help:
	@echo "id-go — Wordmade ID Go SDK"
	@echo ""
	@echo "  make build       Vet and compile"
	@echo "  make test        Run tests"
	@echo "  make test-race   Run tests with race detector"
	@echo "  make lint        Run staticcheck + go vet"
	@echo "  make clean       Remove build artifacts"
