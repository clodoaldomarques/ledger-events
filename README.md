# Ledger Events

> Go backend service responsible for managing accounting events within the Ledger platform.

## Overview

Ledger Events receives accounting-event requests, resolves the processing configuration from Ledger Config, calculates entries from amounts and fees, persists the event in MySQL, and publishes it to SNS (`events-sns-topic`) for asynchronous consumption. It also exposes a read-only, tenant-scoped query to list persisted events with all of their entries.

It is part of a broader set of Go backend services:

```text
                          ┌───────────────────┐
                          │   Ledger Config   │
                          │   Configuration   │
                          └─────────┬─────────┘
                                    │
                          ┌─────────▼─────────┐
                          │   Ledger Events   │
                          │       Go API      │
                          └─────────┬─────────┘
                                    │ Events
                          ┌─────────▼─────────┐
                          │   Ledger Worker   │
                          │ Async Processing  │
                          └───────────────────┘
```

Shared infrastructure (AWS clients, OTel, logging, expression evaluation) comes from [`core-sdk`](https://github.com/clodoaldomarques/core-sdk).

## Architecture

Request flow:

1. `cmd/main.go` is the composition root: it starts OpenTelemetry, builds each adapter once (MySQL, Ledger Config, SNS), injects the use case into the handler, starts Echo, and closes the adapters on graceful shutdown.
2. `internal/adapters/inbound/http/server` wires middlewares (tracing, logging, OTel), health routes, and the events routes (`POST`/`GET /v1/ledger/events`); `/health/ready` uses an injected `ports.HealthChecker`.
3. `internal/adapters/inbound/http/ledger` binds the request to a DTO and delegates to `ports.EventUseCase`.
4. `internal/core/ledger/application.Service.CreateEvent` looks up the config, chooses a processor by `producer`, validates, saves, and emits the event; `Service.ListEvents` validates the tenant-scoped `EventFilter` (including the 3-month maximum range) and queries the repository.
5. `internal/core/ledger/domain` holds the pure rules; expressions are evaluated with `core-sdk/pkg/expression` against the variables `Amounts` and `Fees` (plus `Sum`, `Add`, `Sub`, `Mul`, `Div`). `EventFilter` enforces tenant, date range, optional filters, and pagination limits.
6. `internal/adapters/outbound` contains the MySQL repository (save; paginated event listing with batched entries), SNS publisher, and Ledger Config HTTP client with circuit breaker. Ports live in `internal/core/ledger/ports`; `make arch-check` prevents infrastructure imports from reaching the core.
7. `config` exposes an environment-backed `Config` singleton consumed by the composition root.

## Project layout

```text
cmd/                  application entry point
config/               environment-backed configuration
docs/                 C4/BPMN models, domain models and specs
internal/
  core/ledger/domain       event model and processing rules
  core/ledger/application  orchestration service, tests, benchmarks
  core/ledger/ports        inbound/outbound interfaces and generated mocks
  adapters/inbound/http    Echo server, handlers, shared DTO helpers
  adapters/outbound/mysql  persistence
  adapters/outbound/config Ledger Config HTTP client
  adapters/outbound/sns    SNS publisher and envelope
scripts/
  docker/             Dockerfile, MockServer expectations, OTel/Prometheus config
  k8s/                deployment, service, schema ConfigMap
  sql/                MySQL schema used by docker compose
  terraform/          reference Terraform for the SNS topic (not part of the lab flow)
```

## API

### `POST /v1/ledger/events`

Headers:

- `x-tenant`: tenant identifier, forwarded to Ledger Config and stored on the event.
- `x-cid`: correlation id; generated automatically when absent.

Request body:

```json
{
  "processing_code": "101",
  "program_id": 401,
  "account_id": "00000000-0000-4000-8000-000000000001",
  "producer": "migration",
  "amounts": { "amount": 150.00 },
  "fees": { "iof": 15.99 }
}
```

`account_id` is required and must be a canonical UUID (case-insensitive on input, normalized to lowercase on output/storage; the nil UUID and numeric values are rejected with `400 {"message":"account_id must be a valid UUID"}`). `producer` identifies the event origin and must be `regular`, `balances` or `migration`; a config can define different scripts per flow/producer for the same `processing_code`. Ledger Config is queried at `GET {LEDGER_CONFIG_API_URL}/v1/ledger/config/{processing_code}/{program_id}`; its scripts express calculations such as `Amounts.amount + Fees.iof`. A successful call returns `201` with the saved event and calculated entries.

### `GET /v1/ledger/events`

Read-only query of persisted events for the authenticated organization.

Headers:

- `x-tenant`: tenant identifier injected by Kong from the JWT; used as `org_id` and required by the service.
- `x-cid`: correlation id; generated automatically when absent.

Query string:

| Parameter | Required | Description |
|---|---|---|
| `from` | yes | Inclusive start in RFC3339, converted to UTC |
| `to` | yes | Inclusive end in RFC3339; `from <= to <= from + 3 calendar months` |
| `correlation_id` | no | Exact match |
| `processing_code` | no | Exact match |
| `program_id` | no | Integer `> 0` |
| `account_id` | no | UUID canônico da conta; quando presente e inválido/nulo/numérico retorna `400 {"message":"account_id must be a valid UUID"}` |
| `limit` | no | Default `50`, range `1..200` |
| `offset` | no | Default `0`, minimum `0` |

`org_id` is not accepted in the query string (`400`); the organization always comes from `x-tenant`. Filters matching another organization return `200` with `events: []`. The response contains `events`—each with `correlation_id` and **all** `entries` ordered by `entry_type_id ASC`—and `pagination: {limit, offset, has_more}`. Events are ordered by `created_at DESC, event_id DESC`. Validation failures return `400` with `{"message": "..."}`; internal failures return `500` with `{"message": "internal server error"}`.

```bash
curl -H "Authorization: Bearer $JWT" \
  "http://localhost:30080/ledger-events/v1/ledger/events?from=2026-01-01T00:00:00Z&to=2026-03-31T23:59:59Z&processing_code=101&limit=50&offset=0"
```

```json
{
  "events": [
    {
      "event_id": "9f1d3c5a-7b2e-4c8a-9d10-123456789abc",
      "correlation_id": "3bd713ad-4ffd-93d5-9eaa-2c52f59582e0",
      "org_id": "TN-77add76c-e395-446b-b306-1a0f9cb99a31",
      "processing_code": "101",
      "program_id": 401,
      "account_id": "00000000-0000-4000-8000-000000000001",
      "description": "Compra a vista",
      "producer": "balances",
      "created_at": "2026-02-10T15:00:00Z",
      "entries": [
        {
          "entry_type_id": 101,
          "amount": "165.99",
          "debit_account": "12345",
          "credit_account": "67890",
          "description": "Compra a vista - Cartão"
        }
      ]
    }
  ],
  "pagination": {
    "limit": 50,
    "offset": 0,
    "has_more": false
  }
}
```

### Health

- `GET /health/live` — process is up, no dependency checks.
- `GET /health/ready` — checks MySQL and SNS availability.

## Requirements

- Go 1.26.1+ (see `go.mod`)
- Docker and Docker Compose
- Make
- Optional: `kubectl` for deployment, `mockgen` for mock regeneration, `benchstat` for `make bench-compare`. Terraform is reference-only and no longer needed for the lab.

## Configuration

Create a local `.env` file (gitignored). The current development values are:

| Variable | Default / example |
|---|---|
| `APP_PORT` | `5001` (default in code) |
| `MYSQL_HOST`, `MYSQL_PORT`, `MYSQL_DATABASE` | `localhost`, `3306`, `ledger` |
| `MYSQL_USER`, `MYSQL_PASSWORD` | `admin`, `adminpassword` |
| `AWS_ADDRESS` | `http://localhost:4566` (LocalStack) |
| `AWS_REGION` | `us-east-1` |
| `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY` | `test`, `test` |
| `EVENTS_SNS_TOPIC` | `arn:aws:sns:us-east-1:000000000000:events-sns-topic` |
| `LEDGER_CONFIG_API_URL` | `http://localhost:1080` (MockServer) |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | `localhost:4317` |
| `OTEL_SERVICE_NAME` | `ledger-events` |

Copy `.env.example` to `.env` if needed. `make run` exports `.env` before starting the app; Docker Compose also loads it via `env_file`. Running `go run ./cmd/...` directly does **not** load it; only `APP_PORT` has a code default.

## Running locally

```bash
go mod download
make up                    # docker compose up -d --build (infra + ledger-events)
make docker-logs service=ledger-events
make down                  # docker compose down -v
```

Docker mode is self-contained: Compose starts MySQL, LocalStack, MockServer, OTel, Zipkin, Prometheus, Redis, Stackport and the API itself on `:5001`. The schema comes from `scripts/sql/init.sql`; `scripts/docker/localstack/init.sh` creates the `events-sns-topic`; and Ledger Config is simulated by MockServer (`LEDGER_CONFIG_API_URL=http://mockserver:1080`).

To run the API on the host:

```bash
docker compose up -d mysql localstack mockserver otel-collector zipkin prometheus redis stackport
make run                   # exports .env and starts the API on :5001
```

Quick checks:

```bash
curl http://localhost:5001/health/live
curl http://localhost:5001/health/ready
```

In the Kubernetes lab, `make apply` only applies the manifests; LocalStack resources are provisioned by `infra-local` (`make provision`/`make up`). The manifests read `ledger-events-env` via `envFrom`; `LEDGER_CONFIG_API_URL` points to the real Ledger Config service (`http://ledger-config:5000`). MockServer remains Docker/standalone-only (`http://mockserver:1080`).

## Tests and benchmarks

```bash
go test ./...                                   # no external services required
make arch-check                                 # fails if internal/core imports adapters or infra
make test                                       # coverage in cover.out + HTML viewer
go test -run TestService_CreateEvent ./internal/core/ledger/application
go test -run TestService_ListEvents ./internal/core/ledger/application
go test -run TestListEvents ./internal/adapters/inbound/http/ledger
go test -run TestAccountconfigsApi_FindScriptByLevel ./internal/adapters/outbound/config
```

Benchmarks live in `internal/core/ledger/application/bench_test.go`:

```bash
make bench
make bench-one name=BenchmarkCreateEvent_Success
make bench-parallel
make profile-cpu
```

`make bench-compare` needs `benchstat` installed separately. After changing `internal/core/ledger/ports/outbound.go`, regenerate mocks with `go generate ./internal/core/ledger/ports`.

## Deployment

```bash
make apply                                      # kubectl apply -f scripts/k8s/
make destroy                                    # remove the k8s resources
```

The container image is built and published to Docker Hub by GitHub Actions (`.github/workflows/ci.yml`). Kubernetes deployment expects the `mysql-credentials` and `aws-credentials` secrets, reads non-secret settings from ConfigMap `ledger-events-env`, and applies the schema from `scripts/k8s/configmap.yaml` via an init container. The Service is `ClusterIP` on port `5001`; external traffic reaches it through the Kong gateway at `/ledger-events/v1/ledger/events` (`POST` and `GET`). The `scripts/terraform/` directory is reference-only; the lab topic is created by `infra-local`.

## Versioning

This repository follows Semantic Versioning. The first public release was `v1.0.0`, which adds the `balances` producer and the tenant-scoped event query (`GET /v1/ledger/events`) with filters, pagination and complete entries (spec 006). The current release is `v2.0.0`, which migrates `account_id` from numeric to a canonical UUID string across requests, responses, filters, persistence (`VARCHAR(36)`) and SNS events (local example `00000000-0000-4000-8000-000000000001`); the OpenAPI contract uses `2.0.0`. Tag pushes build and publish `clodoaldomarques/ledger-events:<version>`, while `main` publishes `latest`. The OpenAPI contract in `api/openapi.yaml` uses the same version.

## Documentation and notes

- Structural diagrams (C4, domain model, DER) in Mermaid: `docs/model/*.mmd`, indexed by owner and source in [`docs/model/README.md`](docs/model/README.md). Each spec has a **Diagramas** section linking the diagrams it owns. BPMN process diagrams live in `docs/model/bpmn/*.bpmn` (open with bpmn.io/Camunda). `make diagrams` renders the `.mmd` files to `docs/model/build/*.svg` (requires `@mermaid-js/mermaid-cli`).
- Reverse-engineered specs in Spec Kit format (`spec.md`/`plan.md`/`tasks.md`): [`docs/specs/`](docs/specs/README.md).
- Postman collections are no longer committed: they are generated from `api/openapi.yaml` and published to the workspace by `infra-local/scripts/postman/`. The request shape above is the live contract.
- `AGENTS.md` contains repo-specific guidance for AI coding agents.

## Project status

This is a Go backend engineering study and portfolio project, not a production-ready financial platform.

## Author

**Clodoaldo Marques** — Backend Software Engineer focused on Go, Microservices, Distributed Systems and Cloud-Native architectures.

- GitHub: https://github.com/clodoaldomarques
- LinkedIn: https://www.linkedin.com/in/clodoaldomarques/
