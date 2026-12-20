# Plano de Implementação: Consulta de Eventos Contábeis — `ledger-events`

**Branch**: `006-consulta-de-eventos` | **Data**: 2026-12-20 | **Repo**: `github.com/clodoaldomarques/ledger-events`

**Entrada**: [spec.md](spec.md), `docs/specs/constitution.md`, `docs/specs/platform.md`, specs `001-criacao-de-eventos` e `005-hexagonal-adapters`, `api/openapi.yaml` e código atual.

**Nota**: este plano descreve o trabalho executado nesta branch. `[x]` em `tasks.md` só é marcado após a implementação real e a verificação correspondente.

## Resumo

Adicionar a rota somente leitura `GET /v1/ledger/events` ao `ledger-events`, com filtros opcionais `correlation_id`, `processing_code`, `program_id` e `account_id`, período obrigatório `from`/`to` em RFC3339 limitado a **3 meses de calendário** e paginação `limit`/`offset`. Cada evento retorna **todas** as entries, carregadas em lote (sem N+1), sempre isoladas por `org_id` derivado exclusivamente do header confiável `x-tenant`. A rota permanece atrás do Kong (JWT) e exige `x-tenant` no serviço. O `POST /v1/ledger/events` e os health checks não mudam de comportamento.

## Contexto Técnico

**Linguagem/Versão**: Go 1.26.1 (`go.mod`)

**Dependências principais**: Echo v4.16.0, core-sdk (tracer/logger/HTTP), `go-sql-driver/mysql`, `shopspring/decimal`, `google/uuid`, `testify`, `go.uber.org/mock` (mockgen) e `github.com/DATA-DOG/go-sqlmock` (novo, apenas testes do repositório MySQL; já disponível no cache local v1.5.2)

**Armazenamento**: MySQL `ledger`, tabelas `event` e `entry`; `CREATE TABLE event` ganha índice `idx_event_org_created_at (org_id, created_at)`

**Autenticação/isolation**: Kong valida JWT e injeta `x-tenant`; `core-sdk/pkg/auth.InterceptorWithConfig` continua exigindo o header nas rotas não isentas. O handler proíbe `org_id` na query (`400`) e o domínio/repositório exigem `OrgID` não vazio.

**Testes**: `go test ./...` sem Docker/MySQL/LocalStack; handler com fake de `EventUseCase`, serviço com mocks gomock, domínio com testes de validação e repositório com `sqlmock`.

**Mocks**: após editar `internal/core/ledger/ports/outbound.go`, regenerar `mock.go` com `go generate ./internal/core/ledger/ports`; nunca editar o gerado à mão.

**Plataforma alvo**: serviço HTTP em container (porta default 5001), exposto pelo Kong em `/ledger-events/v1/ledger/events`.

**Restrições**: manter a topologia hexagonal (`internal/core` sem imports de adapters/Echo/MySQL/config/driver); não alterar o contrato de `POST`; não validar JWT dentro do serviço; manter `x-cid` gerado quando ausente; resposta de erro de validação `400 {"message": "..."}` e de infraestrutura `500 {"message": "internal server error"}`.

**Escopo neste repo**: 1 rota GET; 1 filtro de domínio validado; 2 métodos de porta (`EventUseCase.ListEvents`, `EventRepository.ListEvents`); 1 consulta paginada de eventos + 1 consulta em lote de entries; 1 índice no DDL; atualização de OpenAPI, README, AGENTS, platform e diagramas; testes de domínio, serviço, handler, servidor e repositório.

## Verificação da Constituição

*GATE: aplicado antes da implementação e reavaliado no fechamento.*

| Princípio | Situação planejada | Evidência alvo neste repo |
|---|---|---|
| I. Separação em camadas | Passa | `EventFilter` e validação em `internal/core/ledger/domain`; `EventUseCase.ListEvents`/`EventRepository.ListEvents` em `ports`; nenhum import de infra no core (`make arch-check`) |
| II. O domínio calcula, a interface transporta | Passa | Validação de período/filtro/tenant no domínio; handler só faz bind/parse da query string e serializa DTOs |
| III. Configuração por ambiente, com singleton explícito | Passa (inalterado) | Nenhuma variável nova; `config.New()` intacto |
| IV. Observabilidade é parte do request | Passa | Spans `Service::ListEvents` e `Repository::ListEvents`; log estruturado com `cid`, `org_id`, filtros e contagem; `x-cid` propagado/gerado |
| V. Persistência transacional antes da publicação | Passa (inalterado) | Leitura somente; não grava nem publica no SNS |
| VI. Testes unitários determinísticos | Passa | `httptest`, gomock e `sqlmock`; nenhum serviço externo |
| VII. Infraestrutura como código | Passa | Índice adicionado em `scripts/sql/init.sql` e `scripts/k8s/configmap.yaml`; sem mudança de Compose/Terraform |

## Estrutura do Projeto

### Documentação (esta funcionalidade, neste repo)

```text
docs/specs/006-consulta-de-eventos/
├── spec.md      # US1-US3, FR-001..FR-017, SC-001..SC-006 (revisada e aprovada)
├── plan.md      # este documento
└── tasks.md     # fases 0-6 com checkpoints
```

### Código-fonte alvo

```text
internal/
├── core/ledger/
│   ├── domain/
│   │   ├── event.go          # + CorrelationID
│   │   ├── errors.go         # + ErrValidation
│   │   ├── filter.go         # NOVO: EventFilter, defaults/limites, Validate(), addMonths
│   │   └── ...               # processing/regular/balances/migration intactos
│   ├── application/
│   │   └── services.go       # + ListEvents (span, validação, log)
│   └── ports/
│       ├── inbound.go        # EventUseCase + ListEvents
│       ├── outbound.go       # EventRepository + ListEvents
│       └── mock.go           # regenerado
└── adapters/
    ├── inbound/http/
    │   ├── ledger/
    │   │   ├── handler.go    # + ListEvents + mapListError
    │   │   ├── list_request.go # NOVO: parse da query string e proibição de org_id
    │   │   ├── request.go    # (inalterado)
    │   │   └── response.go   # + EventListItemResponse, ListEventsResponse, PaginationResponse
    │   └── server/server.go  # + GET /v1/ledger/events
    └── outbound/mysql/
        └── repository.go     # + ListEvents, buildListEventsQuery, loadEntries
scripts/sql/init.sql          # + INDEX idx_event_org_created_at (org_id, created_at)
scripts/k8s/configmap.yaml    # mesmo DDL
api/openapi.yaml              # + GET /v1/ledger/events e schemas
```

## Decisões de Implementação

| Decisão | Justificativa |
|---|---|
| `GET /v1/ledger/events` no mesmo recurso do `POST` | Padrão REST; evita rota extra e mantém prefixo/versionamento |
| `from`/`to` obrigatórios em RFC3339, inclusivos, convertidos para UTC | Simplicidade e determinismo; rejeita ausência, formato inválido, inversão e intervalo > 3 meses |
| 3 meses de calendário com dia ajustado ao último dia do mês-alvo | `2026-01-31 + 3 meses = 2026-04-30`; anos bissextos e fusos normalizados em UTC |
| `org_id` só via `x-tenant`; `org_id` na query retorna `400` | Evita tentativa de trocar tenant; o valor confiável vem do Kong/interceptor |
| Filtros de outro tenant retornam `200` com `events: []` | Não revela existência de dados de outra organização |
| `EventFilter` validado no domínio e novamente com guarda de tenant no repositório | Defesa em profundidade: nenhum `SELECT` sem `org_id = ?` |
| Paginação por `limit`/`offset` com `has_more` via `LIMIT limit+1` | Simples, determinística com `ORDER BY created_at DESC, event_id DESC` |
| Entries carregadas em lote com `WHERE event_id IN (...)` e `ORDER BY event_id, entry_type_id` | Evita N+1 e garante `entry_type_id ASC` por evento |
| `correlation_id` apenas no DTO de listagem | Preserva o contrato atual do `POST` (`EventResponse` inalterado) |
| Erros de validação (`domain.ErrValidation`) → `400`; demais erros → `500` genérico | Cumpre FR-012 sem alterar o mapeamento `400` do `POST` (`OBS-06` congelado) |
| `github.com/DATA-DOG/go-sqlmock` somente em testes | Testa SQL/scan/agrupamento sem MySQL externo; já em cache v1.5.2 |
| `org_id` vazio no handler → `401` | Defesa adicional além do middleware; nenhum caso chega ao banco |

## Riscos e Mitigações

| Risco | Mitigação |
|---|---|
| Query dinâmica concatenar filtro/valor | Só a estrutura SQL é concatenada; todos os valores usam `?` (NFR-002) |
| Vazamento entre tenants | `org_id = ?` sempre na base do `WHERE`; validação no domínio, serviço e repositório; testes com organizações distintas |
| Entries ausentes serializarem `null` | Handler inicializa `entries` com `make(..., 0, len(...))`; teste de evento sem entries |
| N+1 em entries | Uma única query `IN` para toda a página; teste verifica expectativa de 2 queries |
| Diferença de calendário em `AddDate` (31/01) | Helper próprio com *clamp* ao último dia do mês-alvo; testes de borda (31/01, bissexto, fuso) |
| Regressão no `POST`/health | `EventResponse` e `shared.MapError` intactos; suíte existente permanece verde |
| Mocks dessincronizados após mudar portas | Regenerar com `go generate ./internal/core/ledger/ports` |
| Índice ausente no ambiente k8s | Atualizar `scripts/sql/init.sql` e `scripts/k8s/configmap.yaml` juntos (OBS-07) |

## Fases de Execução

1. **Fase 0 — Baseline**: rodar `go test ./...`, `go build ./...`, `go vet ./...`, `make arch-check` antes de alterar código.
2. **Fase 1 — Domínio**: adicionar `EventFilter`, `ErrValidation`, `CorrelationID` em `Event`, helper de meses com *clamp* e testes unitários.
3. **Fase 2 — Portas e aplicação**: estender `EventUseCase`/`EventRepository`, regenerar mocks, implementar `Service.ListEvents` com span/log e testes.
4. **Fase 3 — Persistência**: `Repository.ListEvents`, `buildListEventsQuery`, `loadEntries`, índice nos DDLs e testes com `sqlmock`.
5. **Fase 4 — HTTP**: parse da query (`list_request.go`), handler, DTOs de resposta, rota no servidor, mapeamento `400`/`401`/`500` e testes de handler/servidor.
6. **Fase 5 — Contrato e documentação**: `api/openapi.yaml`, README, AGENTS, `platform.md`, `docs/specs/README.md`, status da spec 006 e diagramas C4/domínio afetados.
7. **Fase 6 — Fechamento**: `go mod tidy`, `go test ./...`, `go build ./...`, `go vet ./...`, `make arch-check`, `gofmt -l .` e revisão dos critérios de sucesso.

## Verificação

```bash
# executar na raiz do repo
go test ./...
go build ./...
go vet ./...
make arch-check
gofmt -l .

# focados
go test -run TestEventFilter ./internal/core/ledger/domain
go test -run TestService_ListEvents ./internal/core/ledger/application
go test -run TestRepository_ListEvents ./internal/adapters/outbound/mysql
go test -run TestListEvents ./internal/adapters/inbound/http/ledger
go test -run TestListEvents ./internal/adapters/inbound/http/server

# mock após alteração de porta
go generate ./internal/core/ledger/ports
```

Contrato externo: conferir `GET /v1/ledger/events` (sucesso, `400`, `401`, `500`) contra `api/openapi.yaml` e cobrir SC-001 a SC-006.
