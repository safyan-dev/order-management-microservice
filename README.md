# Order Management — Go Microservices

A minimal order management backend built with Go microservices: an HTTP API
gateway (Gin), inter-service communication over gRPC, asynchronous events via
Kafka, and PostgreSQL persistence — one database per service, each service
organized with clean architecture.

## Architecture

See [docs/architecture.md](docs/architecture.md) for the full system diagram
and the request/event flows.

| Service | Protocol | Responsibility |
|---|---|---|
| api-gateway | HTTP (Gin) | Public REST API, JWT validation, forwards to services over gRPC |
| user-service | gRPC | Registration, login (JWT), user lookup |
| product-service | gRPC | Product catalog, transactional stock reservation |
| order-service | gRPC | Order creation, publishes `order.created` to Kafka |
| notification-service | Kafka | Consumes `order.created` events |

## Requirements

- Go 1.27+
- Docker (for local infrastructure, integration tests, and compose stack)
- protoc with `protoc-gen-go` and `protoc-gen-go-grpc` (for `make proto`)

## Quick start

```bash
# generate gRPC code
make proto

# build all services
make build

# start the full stack
make docker-up

# run the end-to-end smoke test
make smoke

# tear down
make docker-down
```

## Development

```bash
cp .env.example .env   # adjust if needed
make test              # unit + integration tests (integration needs Docker)
make lint              # golangci-lint
```

## API

All endpoints are versioned under `/api/v1`. See
[docs/architecture.md](docs/architecture.md) for the endpoint list and
example requests.

## Design decisions

- **One database per service** — services are isolated at the storage level
  and can only reach other services' data through their gRPC APIs.
- **Synchronous calls over gRPC, asynchronous state changes over Kafka** —
  order creation verifies the user and reserves stock synchronously, then
  announces the completed order as an event.
- **Plain SQL with pgx** — every query is visible in code; no ORM.
- **Environment-variable configuration** — simple, explicit, stdlib only.

## Future work

- Refresh tokens and role-based access
- Circuit breakers and retry policies between services
- Distributed tracing (OpenTelemetry)
- Idempotency keys for order creation
- CI pipeline (GitHub Actions)
