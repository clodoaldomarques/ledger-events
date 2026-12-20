# Ledger Events

> Go backend service responsible for managing accounting events within the Ledger platform.

## Overview

Ledger Events receives accounting-event requests, resolves the processing configuration from Ledger Config, calculates entries from amounts and fees, persists the event in MySQL, and publishes it to SNS for asynchronous processing by Ledger Worker.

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
2. `internal/adapters/inbound/http/server` wires middlewares (tracing, logging, OTel), health routes, and the events route; `/health/ready` uses an injected `ports.HealthChecker`.
3. `internal/adapters/inbound/http/ledger` binds the request to a DTO and delegates to `ports.EventUseCase`.
4. `internal/core/ledger/application.Service.CreateEvent` looks up the config, chooses a processor by `producer`, validates, saves, and emits the event.
5. `internal/core/ledger/domain` holds the pure rules; expressions are evaluated with `core-sdk/pkg/expression` against the variables `Amounts` and `Fees` (plus `Sum`, `Add`, `Sub`, `Mul`, `Div`).
6. `internal/adapters/outbound` contains the MySQL repository, SNS publisher, and Ledger Config HTTP client with circuit breaker. Portas ficam em `internal/core/ledger/ports`; `make arch-check` impede imports de infra no core.
7. `config` exposes an environment-backed `Config` singleton consumed by the composition root.

## Project layout

```text
cmd/                  application entry point
config/               environment-backed configuration
docs/                 C4 diagrams and Postman collection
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
  terraform/          SNS topic provisioned on LocalStack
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
  "account_id": 123,
  "producer": "migration",
  "amounts": { "amount": 150.00 },
  "fees": { "iof": 15.99 }
}
```

`producer` identifies the event origin and must be `regular`, `balances` or `migration`; a config can define different scripts per flow/producer for the same `processing_code`. Ledger Config is queried at `GET {LEDGER_CONFIG_API_URL}/v1/ledger/config/{processing_code}/{program_id}`; its scripts express calculations such as `Amounts.amount + Fees.iof`. A successful call returns `201` with the saved event and calculated entries.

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

Copie `.env.example` para `.env` se necessário. `make run` exports `.env` before starting the app; Docker Compose também o carrega via `env_file`. Running `go run ./cmd/...` directly does **not** load it; only `APP_PORT` has a code default.

## Running locally

```bash
go mod download
make up                    # docker compose up -d --build (infra + ledger-events)
make docker-logs service=ledger-events
make down                  # docker compose down -v
```

Docker mode é unitário: o Compose sobe MySQL, LocalStack, MockServer, OTel, Zipkin, Prometheus, Redis, Stackport e a própria API em `:5001`. O schema vem de `scripts/sql/init.sql`; `scripts/docker/localstack/init.sh` cria o tópico `events-sns-topic`; e o Ledger Config é simulado pelo MockServer (`LEDGER_CONFIG_API_URL=http://mockserver:1080`).

Para rodar a API no host:

```bash
docker compose up -d mysql localstack mockserver otel-collector zipkin prometheus redis stackport
make run                   # exports .env and starts the API on :5001
```

Quick checks:

```bash
curl http://localhost:5001/health/live
curl http://localhost:5001/health/ready
```

No cluster, `make apply` apenas aplica os manifests; os recursos do LocalStack são provisionados pelo `infra-local` (`make provision`/`make up`). Os manifests leem `ledger-events-env` via `envFrom`; `LEDGER_CONFIG_API_URL` aponta para o Ledger Config real (`http://ledger-config:5000`). O MockServer permanece apenas no modo Docker/unitário (`http://mockserver:1080`).

## Tests and benchmarks

```bash
go test ./...                                   # no external services required
make arch-check                                 # fails if internal/core imports adapters or infra
make test                                       # coverage in cover.out + HTML viewer
go test -run TestService_CreateEvent ./internal/core/ledger/application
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

The container image is built and published to Docker Hub by GitHub Actions (`.github/workflows/ci.yml`). Kubernetes deployment expects the `mysql-credentials` and `aws-credentials` secrets, reads non-secret settings from ConfigMap `ledger-events-env`, and applies the schema from `scripts/k8s/configmap.yaml` via an init container. The Service is `ClusterIP` on port `5001`; external traffic reaches it through the Kong gateway at `/ledger-events/v1/ledger/events`. The `scripts/terraform/` directory is reference-only; the lab topic is created by `infra-local`.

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
