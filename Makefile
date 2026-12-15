SHELL := /bin/bash
GO := $(shell command -v go 2>/dev/null || echo /opt/homebrew/bin/go)

SERVICES := api-gateway user-service product-service order-service notification-service

BIN_DIR := bin
PROTO_DIR := proto
GEN_DIR := gen

.PHONY: all
all: build

## proto: generate Go code from protobuf definitions (requires protoc + go plugins)
.PHONY: proto
proto:
	@mkdir -p $(GEN_DIR)
	@protoc \
		--proto_path=$(PROTO_DIR) \
		--go_out=$(GEN_DIR) --go_opt=paths=source_relative \
		--go-grpc_out=$(GEN_DIR) --go-grpc_opt=paths=source_relative \
		$$(find $(PROTO_DIR) -name '*.proto')

## build: compile all services into ./bin
.PHONY: build
build: $(SERVICES:%=build-%)

build-%:
	@mkdir -p $(BIN_DIR)
	$(GO) build -o $(BIN_DIR)/$* ./cmd/$*

## test: run unit + integration tests (integration tests require Docker)
.PHONY: test
test:
	$(GO) test ./...

test-unit:
	$(GO) test -short ./...

## docker-up / docker-down: local infrastructure + services
.PHONY: docker-up
docker-up:
	docker compose -f deployments/docker-compose.yml up -d --build

.PHONY: docker-down
docker-down:
	docker compose -f deployments/docker-compose.yml down -v

## smoke: end-to-end API check against a running stack
.PHONY: smoke
smoke:
	./scripts/smoke-test.sh

## lint: golangci-lint (requires golangci-lint on PATH)
.PHONY: lint
lint:
	golangci-lint run

## tidy: sync go.mod
.PHONY: tidy
tidy:
	$(GO) mod tidy

## hooks: activate the git hooks (conventional commit + gofmt/build gate)
.PHONY: hooks
hooks:
	git config core.hooksPath .githooks
	@echo "git hooks enabled: .githooks (commit-msg, pre-commit)"

## clean: remove build output
.PHONY: clean
clean:
	rm -rf $(BIN_DIR)
