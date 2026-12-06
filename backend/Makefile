.PHONY: build generate check-layout check-service-arch test test-unit test-integration test-e2e

VERSION ?= $(shell ./scripts/resolve-version.sh)
LDFLAGS ?= -s -w -X main.Version=$(VERSION)

build:
	CGO_ENABLED=0 go build -ldflags="$(LDFLAGS)" -trimpath -o bin/server ./cmd/server

generate:
	go generate ./ent
	go generate ./cmd/server

check-service-arch:
	./scripts/check-service-arch.sh

check-layout: check-service-arch
	./scripts/check-source-layout.sh

test: check-layout
	./scripts/run-go-tests.sh default
	golangci-lint run ./...

test-unit:
	./scripts/run-go-tests.sh unit

test-integration:
	./scripts/run-go-tests.sh integration

test-e2e:
	./scripts/e2e-test.sh

test-e2e-local:
	go test -tags=e2e -v -timeout=300s ./internal/integration/...
