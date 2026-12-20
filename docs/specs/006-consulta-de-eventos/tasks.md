# Tarefas: `ledger-events` — Consulta de Eventos Contábeis

**Repo**: `github.com/clodoaldomarques/ledger-events`

**Branch**: `006-consulta-de-eventos`

**Entrada**: [spec.md](spec.md) e [plan.md](plan.md) deste diretório; `docs/specs/constitution.md`, `docs/specs/platform.md` e código atual.

**Convenção**: `[ ]` = a fazer; `[x]` = concluído **no código e verificado**. Cada checkpoint exige `go test ./...`, `go build ./...` e `go vet ./...` verdes.

## Fase 0: Baseline

- [x] T001 Rodar `go test ./...`, `go build ./...`, `go vet ./...` e `make arch-check` antes de qualquer alteração
- [x] T002 [P] Conferir `api/openapi.yaml`, `README.md`, `AGENTS.md`, `docs/specs/platform.md` e `docs/model/` como pontos de atualização

**Checkpoint**: suíte verde no estado inicial.

---

## Fase 1: Domínio

- [x] T003 [US2] Adicionar `ErrValidation` em `internal/core/ledger/domain/errors.go`
- [x] T004 [US1] Criar `internal/core/ledger/domain/filter.go` com `EventFilter`, `DefaultLimit`, `MaxLimit`, `MaxRangeMonths`, validação de tenant/datas/filtros/paginação e helper de soma de meses de calendário com *clamp*
- [x] T005 [US3] Adicionar `CorrelationID` em `domain.Event`
- [x] T006 [US1][US2] Criar testes de `EventFilter.Validate()` e do limite de 3 meses (borda exata, 31/01, bissexto, fuso, datas ausentes/invertidas, IDs/limit/offset inválidos, org vazia)

**Checkpoint**: testes de domínio verdes.

---

## Fase 2: Portas e aplicação

- [x] T007 [US1] Adicionar `ListEvents(ctx, cid, orgID, filter) ([]domain.Event, bool, error)` em `ports.EventUseCase`
- [x] T008 [US1] Adicionar `ListEvents(ctx, cid, filter) ([]domain.Event, bool, error)` em `ports.EventRepository`
- [x] T009 Regenerar `internal/core/ledger/ports/mock.go` com `go generate ./internal/core/ledger/ports`
- [x] T010 [US1][US2] Implementar `Service.ListEvents` em `internal/core/ledger/application/services.go` (span `Service::ListEvents`, `OrgID` vindo do header, validação no domínio, log com cid/org/filtros/contagem)
- [x] T011 [US1][US2] Criar testes `TestService_ListEvents` (sucesso com filtros, org vazia sem chamar repositório, filtro inválido sem chamar repositório, erro do repositório propagado)

**Checkpoint**: application e ports compilam e testes passam.

---

## Fase 3: Repositório MySQL e schema

- [x] T012 [US1][US3] Implementar `buildListEventsQuery(filter)` com `org_id = ? AND created_at >= ? AND created_at <= ?` sempre presentes, filtros opcionais parametrizados, `ORDER BY created_at DESC, event_id DESC LIMIT ? OFFSET ?` (limit+1)
- [x] T013 [US1][US3] Implementar `Repository.ListEvents` com validação de tenant/filtro, scan de eventos, truncamento de `limit+1` para `has_more` e carga de entries em lote (`IN (...)`, `ORDER BY event_id, entry_type_id`)
- [x] T014 [US1][US3] Adicionar índice `idx_event_org_created_at (org_id, created_at)` em `scripts/sql/init.sql` e `scripts/k8s/configmap.yaml`
- [x] T015 [US3] Adicionar `github.com/DATA-DOG/go-sqlmock` (v1.5.2) para testes de repositório
- [x] T016 [US1][US2][US3] Criar testes `TestRepository_ListEvents` (query/args com e sem filtros, `has_more`, entries agrupadas e ordenadas, lista vazia sem query de entries, org vazia bloqueada, erro de banco propagado)

**Checkpoint**: testes de repositório verdes sem MySQL externo.

---

## Fase 4: HTTP

- [x] T017 [US1] Criar `internal/adapters/inbound/http/ledger/list_request.go`: parse de `from`/`to`/filtros/`limit`/`offset`, defaults, rejeição de `org_id` na query e erros `domain.ErrValidation`
- [x] T018 [US1][US3] Adicionar DTOs de resposta de listagem (`EventListItemResponse` com `correlation_id`, `ListEventsResponse`, `PaginationResponse`) mantendo `EventResponse` do `POST` inalterado
- [x] T019 [US1][US2] Implementar `Handler.ListEvents` (401 sem tenant, 400 para validação, 500 genérico com log para infraestrutura, 200 com `events: []` e todas as entries)
- [x] T020 [US1] Registrar `GET /v1/ledger/events` em `internal/adapters/inbound/http/server/server.go` sob o interceptor de autenticação
- [x] T021 [US1][US2][US3] Criar testes de handler e servidor: sucesso com filtros, paginação, entries completas/[] e ordenadas, `org_id` proibido, datas inválidas/ausentes/invertidas/>3 meses, IDs/limit/offset inválidos, erro de validação vs erro interno, tenant isolado, 401 sem `x-tenant`, `x-cid` gerado/reutilizado

**Checkpoint**: handler e servidor verdes; `POST` e health inalterados.

---

## Fase 5: Contrato e documentação

- [x] T022 [US1] Atualizar `api/openapi.yaml` com `GET /v1/ledger/events`, parâmetros, respostas `200`/`400`/`401`/`500` e schemas de listagem/paginação
- [x] T023 [P] Atualizar `README.md` com a nova rota, filtros, período máximo e exemplo de resposta
- [x] T024 [P] Atualizar `AGENTS.md` (rotas, isolamento por tenant, testes de repositório com sqlmock, índice e regeneração de mocks)
- [x] T025 [P] Atualizar `docs/specs/platform.md` (DDL com índice e verificação da nova suíte)
- [x] T026 [P] Atualizar `docs/specs/README.md` e status da spec 006 para implementada
- [x] T027 [P] Atualizar diagramas afetados em `docs/model/` (domínio com `CorrelationID`/`EventFilter` e componente com `GET /v1/ledger/events`/`ListEvents`)
- [x] T031 [P] Regenerar as collections a partir de `api/openapi.yaml` e publicar no workspace do Postman (`infra-local/scripts/postman/generate.py` e `publish.py --apply --prune --prune-environments`)

**Checkpoint**: contrato e documentação refletem o código; collections e environments do Postman publicados com a rota `GET /v1/ledger/events` e as versões atualizadas.

---

## Fase 6: Fechamento

- [x] T028 Rodar `go mod tidy`
- [x] T029 Rodar `gofmt -l .`, `go test ./...`, `go build ./...`, `go vet ./...` e `make arch-check`
- [x] T030 Revisar SC-001 a SC-006 e confirmar que `POST /v1/ledger/events` e `/health/*` permanecem inalterados

## Dependências e Ordem de Execução

- Fase 0 bloqueia as demais.
- Fase 1 bloqueia Fase 2 e Fase 3 (validação de `EventFilter`).
- Fase 2 bloqueia Fase 4 (porta de entrada e serviço).
- Fase 3 bloqueia Fase 4 apenas para o comportamento completo do handler.
- Fase 5 depende de Fases 1-4 para descrever o contrato final.
- Fase 6 encerra a entrega.
