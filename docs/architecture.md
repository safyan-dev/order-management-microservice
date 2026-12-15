# Architecture

## System overview

```mermaid
flowchart LR
    Client[HTTP Client] --> GW[api-gateway<br/>Gin REST :8080]
    GW -- gRPC --> US[user-service :50051]
    GW -- gRPC --> PS[product-service :50052]
    GW -- gRPC --> OS[order-service :50053]
    OS -- gRPC --> US
    OS -- gRPC --> PS
    US --> UDB[(user_db)]
    PS --> PDB[(product_db)]
    OS --> ODB[(order_db)]
    OS -- publishes order.created --> K[(Kafka topic<br/>order.created)]
    K -- consumes --> NS[notification-service]
```

Five services, four databases per the table below. The gateway is the only
service exposed over HTTP; everything else speaks gRPC on the internal
network. One PostgreSQL instance per service — no service reads another
service's database.

| Service | Transport | Database | Owns |
|---|---|---|---|
| api-gateway | HTTP (Gin) | none | routing, JWT validation, REST↔gRPC translation |
| user-service | gRPC :50051 | user_db | accounts, bcrypt password hashing, JWT issuing |
| product-service | gRPC :50052 | product_db | catalog, transactional stock reservation |
| order-service | gRPC :50053 | order_db | orders, orchestration, event publishing |
| notification-service | Kafka | none | order.created consumption |

## Request flow: creating an order

```mermaid
sequenceDiagram
    participant C as Client
    participant GW as api-gateway
    participant US as user-service
    participant PS as product-service
    participant OS as order-service
    participant ODB as order_db
    participant K as Kafka

    C->>GW: POST /api/v1/orders (Bearer token)
    GW->>GW: JWT middleware → user_id
    GW->>OS: CreateOrder(user_id, items)
    OS->>US: GetUser(user_id)
    US-->>OS: user exists
    OS->>PS: ReserveStock(items)
    PS->>PS: SELECT ... FOR UPDATE, validate, decrement (1 tx)
    PS-->>OS: reserved items (name, unit price)
    OS->>ODB: INSERT order + order_items (1 tx)
    OS-->>GW: order
    GW-->>C: 201 Created
    OS--)K: publish order.created
    K--)NS: consume → log / email stub
```

Design rule: **synchronous gRPC for what must succeed before the order
exists** (user verification, stock reservation, persistence);
**asynchronous Kafka for what only needs to observe** (notifications).
The known crash window between persisting the order and publishing the
event is documented in `internal/order/usecase/order.go` and listed under
future work (transactional outbox).

## Order flow guarantees

- **Stock is never oversold.** Reservation locks product rows
  (`SELECT ... FOR UPDATE`), validates every item against the locked state,
  then decrements — all inside one transaction. A single shortfall rolls
  everything back. Row locks are taken in sorted id order to prevent
  deadlocks between concurrent reservations.
- **Order totals are computed server-side.** Prices come from the locked
  rows at reservation time, never from the HTTP request body.
- **Events are delivered at-least-once.** The consumer commits offsets only
  after successful handling; failures are redelivered. Handlers must be
  idempotent; undecodable messages are skipped so one bad payload cannot
  wedge a consumer group.
- **Identity is verified once, statelessly.** The user service signs a
  short-lived HMAC-SHA256 JWT at login; the gateway verifies it on every
  request and never trusts user ids from request bodies.

## REST API

All endpoints are versioned under `/api/v1`. Errors use a uniform envelope:
`{"error": {"code": "...", "message": "..."}}`.

| Method | Path | Auth | Description |
|---|---|---|---|
| POST | /api/v1/auth/register | — | create account (email, password ≥ 8, name) |
| POST | /api/v1/auth/login | — | exchange credentials for a JWT |
| GET | /api/v1/users/me | ✓ | own profile |
| POST | /api/v1/products | ✓ | create catalog product |
| GET | /api/v1/products | — | list catalog |
| GET | /api/v1/products/:id | — | get one product |
| POST | /api/v1/orders | ✓ | place order: `{"items":[{"product_id","quantity"}]}` |
| GET | /api/v1/orders/:id | ✓ | get order |
| GET | /api/v1/users/me/orders | ✓ | own order history |

## Code organization

A single Go module. Each business service follows the same clean
architecture layout; dependencies point strictly inward:

```
internal/<service>/
├── domain/          # entities + invariants; imports nothing external
├── usecase/         # orchestration; depends only on interfaces (ports)
├── adapter/         # implements the ports: grpc/, repository/, kafka/
└── infrastructure/  # composition root: config, connections, wiring
```

- `domain` holds business rules with zero framework imports.
- `usecase` declares the interfaces it needs (repository, clients,
  publisher) and contains the interesting logic — e.g. the order
  orchestration — independently of any technology.
- `adapter` provides the concrete PostgreSQL/gRPC/Kafka implementations.
- `infrastructure` wires everything and is the only place concrete types
  meet.
- `cmd/<service>/main.go` is a thin entry point calling `infrastructure.Run`.

## Testing

Integration-first: `tests/integration` boots real PostgreSQL and Kafka via
testcontainers and drives real flows — full user journeys through the
gateway, transactional guarantees, event delivery. Services are exercised
through their real gRPC servers over buffered connections. Suites skip
automatically when Docker is unavailable. A handful of unit tests cover the
primitives that must be correct in isolation (JWT, bcrypt). CI should run
`make test` with Docker.

## Running locally

```bash
make docker-up    # full stack on :8080
make smoke        # scripted end-to-end check
make docker-down  # stop and remove volumes
```
