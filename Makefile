GO ?= go
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

.PHONY: fmt vet test race build check

fmt:
	$(GO) fmt ./...

vet:
	$(GO) vet ./...

test:
	$(GO) test ./...

race:
	$(GO) test -race ./...

build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "-X main.version=$(VERSION)" -o bin/gitmate ./cmd/gitmate

check:
	$(MAKE) fmt
	$(MAKE) vet
	$(MAKE) test
	$(MAKE) race
	$(MAKE) build
