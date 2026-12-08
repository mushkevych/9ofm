SHELL=/bin/bash
BIN=9ofm
GOOS ?= $(shell go env GOOS)
GOARCH ?= $(shell go env GOARCH)
BUILD_PATH=bin/$(GOOS)/$(GOARCH)/$(BIN)


.PHONY: all run debug build test test-race test-static-analysis vend clean

all: clean vend build

## For development

run: build
	"$(BUILD_PATH)"

debug: build
	dlv --listen=:2345 --headless=true --api-version=2 --accept-multiclient exec "$(BUILD_PATH)"

build:
	GOOS="$(GOOS)" GOARCH="$(GOARCH)" go build -ldflags "-X main.sha1ver=$$(git rev-parse HEAD) -X main.buildTime=$$(date +'%Y-%m-%dT%T')" -gcflags="all=-N -l" -o "$(BUILD_PATH)" .

test:
	./scripts/test-coverage.sh

test-race:
	go test -cover -v -race ./...

test-static-analysis:
	go vet ./...
	GOOS=plan9 GOARCH=amd64 go vet ./...

#  add missing and remove unused modules
vend: 
	go mod vendor
	go mod tidy
	
clean:
	rm -rf dist
	go clean
