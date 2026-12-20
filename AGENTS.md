# AGENTS.md — ledger-events

Single Go binary (`cmd/main.go`) with Echo routes in `internal/adapters/inbound/http/server`. The only business route is `POST /v1/ledger/events`; it expects `x-tenant` and generates `x-cid` when absent. The handler (`internal/adapters/inbound/http/ledger`) receives an injected `ports.EventUseCase`, binds the request to a DTO, and delegates to `internal/core/ledger/application.Service.CreateEvent`, which picks a domain processor by `producer` (`regular`/`balances`/`migration`), saves the event, and emits it. `cmd/main.go` is the composition root: it builds the MySQL, Ledger Config, and SNS adapters once and injects them.

## Verification
- `go test ./...` passes with no Docker or external services: tests use gomock, in-memory fakes, and `httptest`; there is no integration suite. Focused runs: `go test -run TestService_CreateEvent ./internal/core/ledger/application`, `go test -run TestAccountconfigsApi_FindScriptByLevel ./internal/adapters/outbound/config`.
- `make arch-check` fails if `internal/core/**` imports adapters or infrastructure (AWS SDK, Echo, root `config`, MySQL driver, gobreaker).
- Avoid `make test` for quick checks: it writes `cover.out` and opens an HTML coverage viewer. No linter, CI workflow, or typecheck config is checked in; use `gofmt -l .` and `go vet ./...`.
- Benchmarks are in `internal/core/ledger/application/bench_test.go`. `make bench`, `make bench-one name=BenchmarkCreateEvent_Success`, `make bench-parallel`, and `make profile-*` already exclude tests with `-run=^$`; `bench-compare` requires `benchstat` installed separately.

## Config and local runtime
- `make run` exports `.env` before `go run cmd/main.go`; plain `go run ./cmd/...` does not load `.env` and leaves DB/AWS/API settings empty (`APP_PORT` alone defaults to 5001).
- `config.New()` is a `sync.Once` singleton: the first call fixes env-derived values, and later `With...` options mutate the shared instance. The config-adapter test now injects the httptest URL directly, but the singleton behavior remains for other callers. Do not expect fresh config per call.
- Docker standalone: `make up` / `make docker-up` = `docker compose up -d --build`, which starts MySQL, LocalStack, MockServer, OTel, Zipkin, Prometheus, Redis, Stackport **and** `ledger-events` (image `clodoaldomarques/ledger-events:local`). `make down` / `make docker-down` = `docker compose down -v`.
- `scripts/docker/localstack/init.sh` creates the `events-sns-topic` through LocalStack's `ready.d` hook, and `scripts/sql/init.sql` initializes MySQL, so Docker mode does not need Terraform. Compose loads `.env` and overrides `MYSQL_HOST=mysql`, AWS/OTel endpoints and `LEDGER_CONFIG_API_URL=http://mockserver:1080`.
- Kubernetes: `make apply` only runs `kubectl apply -f scripts/k8s/`; the lab resources are provisioned by `infra-local` (`make provision`/`make up`), and `scripts/terraform/` is reference-only. ConfigMap `ledger-events-env` mirrors the non-secret part of `.env`; the deployment consumes it with `envFrom` and keeps `mysql-credentials`/`aws-credentials` secret refs. `LEDGER_CONFIG_API_URL` points to the real Ledger Config service (`http://ledger-config:5000`), while MockServer (`http://mockserver:1080`) is used only by Docker/unit mode.
- `/health/ready` checks MySQL + SNS through an injected `ports.HealthChecker`; `/health/live` is dependency-free.
- Ledger Config expressions use core-sdk `expr-lang` env names `Amounts`, `Fees` (plus `Sum`, `Add`, `Sub`, `Mul`, `Div`), e.g. `Amounts.amount + Fees.iof`. Singular `Amount`/`Fee` will not resolve.

## Generated and stale files
- `internal/core/ledger/ports/mock.go` is generated: after editing `ports/outbound.go`, run `go generate ./internal/core/ledger/ports` (`mockgen`, `go.uber.org/mock`). Never edit the generated file by hand.
- `docs/model/*.mmd` are structural diagram projections (C4, domain, DER), indexed with owner/source in `docs/model/README.md`; each spec's **Diagramas** section links them. `make diagrams` renders to gitignored `docs/model/build/` using `mmdc` (`@mermaid-js/mermaid-cli`) or the `minlag/mermaid-cli` Docker image. Behavior diagrams stay inline in `spec.md`, except BPMN (`docs/model/bpmn/*.bpmn`), which is XML with DI and is opened in bpmn.io/Camunda; `make diagrams` does not render it.
- Postman collections are generated from `api/openapi.yaml` by `infra-local/scripts/postman/` and published to the workspace; no collection JSON is committed. Trust `internal/adapters/inbound/http/ledger/request.go` for the live payload: `processing_code`, `program_id`, `account_id`, `producer`, `amounts`, `fees`.

## Infra targets
- Docker: `make up` / `make docker-up` builds and starts everything (infra + API) without Terraform; `make down` / `make docker-down` removes containers and volumes.
- Kubernetes: `make apply` only deploys `scripts/k8s/` (expects `mysql-credentials` and `aws-credentials` secrets). Lab resources come from `infra-local` (`make provision`/`make up`); `scripts/terraform/` is reference-only. `make destroy`/`reload` only touch the manifests.
