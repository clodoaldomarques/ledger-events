# Especificação da Funcionalidade: Consulta de Eventos Contábeis — `ledger-events`

**Branch da funcionalidade**: `006-consulta-de-eventos`

**Criado**: 2026-12-20

**Repo**: `github.com/clodoaldomarques/ledger-events`

**Status**: Implementada — spec, plano e tarefas concluídos na branch `006-consulta-de-eventos`

**Entrada**: solicitação do usuário; `docs/specs/constitution.md`, `docs/specs/platform.md`, specs `001-criacao-de-eventos` e `005-hexagonal-adapters`, `api/openapi.yaml` e código atual.

> **Escopo**: esta spec é **prescritiva** e adiciona uma consulta somente leitura ao `ledger-events`. Ela não altera o contrato de criação (`POST /v1/ledger/events`), o cálculo de entries, a persistência de escrita nem a publicação no SNS. O plano está em [`plan.md`](plan.md) e as tarefas em [`tasks.md`](tasks.md).

## Contexto e Escopo

### Finalidade

Permitir que um usuário autenticado consulte a lista de eventos contábeis já persistidos no `ledger-events`, aplicando filtros por `correlation_id`, `processing_code`, `program_id` e `account_id` dentro de um intervalo de datas obrigatório e limitado a **3 meses**, recebendo cada evento com **todas** as suas `entries`.

A consulta é estritamente isolada por organização (`org_id`): a organização vem do contexto autenticado (`x-tenant` injetado pelo Kong a partir do JWT) e nunca de um parâmetro escolhido pelo chamador.

### Fronteiras do sistema

```mermaid
flowchart LR
    Client[Cliente autenticado] -->|"Bearer JWT<br/>GET /v1/ledger/events?..."| Kong[Kong<br/>valida JWT<br/>injeta x-tenant]
    Kong -->|GET| API[ledger-events]
    API -->|"SELECT WHERE org_id = x-tenant<br/>+ filtros + período"| DB[(MySQL ledger<br/>event + entry)]
    API -.->|OTLP| Collector[OTel Collector]
```

### Responsabilidades

- Receber e validar os parâmetros de filtro e o intervalo de datas.
- Autenticar a chamada na borda (Kong/JWT) e exigir `x-tenant`.
- Aplicar obrigatoriamente o escopo `org_id = x-tenant` em toda consulta.
- Retornar eventos ordenados, paginados, com todas as entries associadas.
- Propagar `x-cid` e registrar span/log da consulta.

### Fora do escopo

- Alterar a criação de eventos, cálculo de entries, escrita no MySQL ou publicação no SNS.
- Consultar evento único por `event_id` (`GET /v1/ledger/events/:event_id`).
- Atualizar ou excluir eventos.
- Implementar validação de JWT dentro do `ledger-events` (continua na borda, conforme `platform.md` e `infra-local/minikube/kong/README.md`).
- Alterar o mapeamento de erros do `POST` existente (`OBS-06`).
- Exportação CSV/PDF, agregações ou relatórios.

### Atores e sistemas participantes

| Nome | Tipo | Papel |
|---|---|---|
| Cliente autenticado | Ator | Envia a consulta com `Authorization: Bearer <jwt>` via Kong |
| Kong | Gateway | Valida JWT (`iss`/`exp`), remove `x-tenant` do cliente e injeta o tenant do consumidor |
| `ledger-events` | Serviço HTTP | Valida filtros, aplica escopo por tenant e consulta os eventos |
| MySQL `ledger` | Banco | Fonte dos dados nas tabelas `event` e `entry` |
| OTel Collector | Observabilidade | Recebe traces/métricas/logs da consulta |

### Glossário

| Termo | Significado neste projeto |
|---|---|
| Evento | Registro em `event` com `event_id`, `correlation_id`, `org_id`, `processing_code`, `program_id`, `account_id`, `description`, `producer`, `created_at` |
| Entry | Linha em `entry` associada a um evento, com `entry_type_id`, `amount`, `debit_account`, `credit_account`, `description` |
| `org_id` / tenant | Organização autenticada; chega confiavelmente em `x-tenant` após o Kong |
| `x-cid` | Correlation id da requisição; gerado quando ausente, como nas demais rotas |
| Período | Intervalo `[from, to]` sobre `event.created_at`, máximo de 3 meses de calendário |

## Cenários de Usuário e Testes *(obrigatório)*

### US1 — Consultar eventos com filtros e período (Prioridade: P1)

Como usuário autenticado, quero listar eventos contábeis da minha organização filtrando por `correlation_id`, `processing_code`, `program_id` e/ou `account_id` dentro de um intervalo de datas de até 3 meses, para auditar e conciliar lançamentos.

**Por que esta prioridade**: é o objetivo central da funcionalidade e a base para qualquer consulta operacional.

**Teste independente**: autenticar via Kong (ou enviar `x-tenant` no modo direto), chamar `GET /v1/ledger/events?from=...&to=...` com e sem cada filtro e verificar status, conteúdo, ordenação e paginação.

**Cenários de aceitação**:

1. **Dado** `from` e `to` válidos com intervalo de até 3 meses e `x-tenant` presente, **Quando** a consulta é feita sem filtros extras, **Então** o serviço retorna `200` com os eventos daquela organização com `created_at` dentro de `[from, to]`.
2. **Dado** `correlation_id=abc-123`, **Quando** a consulta é feita, **Então** somente eventos com `correlation_id` exatamente igual a `abc-123` (e do tenant) são retornados.
3. **Dado** `processing_code=101`, **Quando** a consulta é feita, **Então** somente eventos com `processing_code` exatamente igual a `101` são retornados.
4. **Dado** `program_id=401` ou `account_id=123`, **Quando** a consulta é feita, **Então** o filtro numérico correspondente é aplicado em conjunto com os demais filtros (`AND`).
5. **Dado** mais de um filtro informado, **Quando** a consulta é feita, **Então** todos são combinados com `AND`.
6. **Dado** nenhum evento satisfaz os critérios, **Quando** a consulta é feita, **Então** a resposta é `200` com `events: []` (nunca `404` e nunca `null`).
7. **Dado** os parâmetros `from` ou `to` ausentes, **Quando** a consulta é feita, **Então** o serviço responde `400` com `{"message": "..."}`.
8. **Dado** `from` ou `to` em formato inválido (não RFC3339), **Quando** a consulta é feita, **Então** o serviço responde `400`.
9. **Dado** `from > to`, **Quando** a consulta é feita, **Então** o serviço responde `400`.
10. **Dado** `to` posterior a `from` + 3 meses de calendário, **Quando** a consulta é feita, **Então** o serviço responde `400` com mensagem indicando o limite máximo de 3 meses.
11. **Dado** intervalo exatamente igual a 3 meses de calendário, **Quando** a consulta é feita, **Então** a consulta é aceita.
12. **Dado** `program_id` ou `account_id` não numérico, `<= 0` ou vazio quando presente, **Quando** a consulta é feita, **Então** o serviço responde `400`.
13. **Dado** `limit` ou `offset` inválidos (não numéricos, `limit <= 0`, `limit > 200` ou `offset < 0`), **Quando** a consulta é feita, **Então** o serviço responde `400`.
14. **Dado** eventos no intervalo, **Quando** a resposta é montada, **Então** eles vêm ordenados por `created_at DESC` e, como desempate determinístico, `event_id DESC`.
15. **Dado** mais eventos que o `limit`, **Quando** a consulta é feita, **Então** a resposta respeita `limit`/`offset` e retorna `pagination.has_more` corretamente; a página seguinte não repete nem omite eventos da ordenação.

---

### US2 — Autenticação e isolamento entre organizações (Prioridade: P1)

Como responsável pela segurança, quero que apenas chamadas autenticadas acessem a consulta e que uma organização nunca consiga ver eventos de outra, mesmo conhecendo filtros ou identificadores de outra org.

**Por que esta prioridade**: vazamento entre tenants em eventos contábeis é um incidente crítico; é critério de aceite explícito do usuário.

**Teste independente**: chamar a rota sem JWT via Kong, chamar o serviço direto sem `x-tenant`, e tentar consultar eventos da org B usando o `x-tenant`/token da org A com filtros que existem apenas na org B.

**Cenários de aceitação**:

1. **Dado** chamada via Kong sem `Authorization: Bearer <jwt>`, token inválido ou expirado, **Quando** a requisição chega à rota, **Então** o Kong responde `401` e a requisição não chega ao `ledger-events`.
2. **Dado** chamada direta ao serviço sem `x-tenant`, **Quando** o middleware de autenticação executa, **Então** o serviço responde `401` (`missing tenant`), como nas demais rotas não isentas.
3. **Dado** chamada feita por um cliente com `x-tenant: TN-A` forjado no header via Kong, **Quando** o Kong processa, **Então** o header do cliente é removido e substituído pelo tenant do consumidor do JWT; o serviço usa somente o valor reinjetado.
4. **Dado** `x-tenant: TN-A` (via Kong ou chamada direta autorizada), **Quando** a consulta é executada, **Então** o SQL contém obrigatoriamente `org_id = 'TN-A'` em conjunto com os demais filtros.
5. **Dado** existem eventos `TN-B` com `correlation_id=abc`, `processing_code=101`, `program_id=401`, `account_id=123` e o chamador é `TN-A` usando esses mesmos filtros, **Quando** a consulta é feita, **Então** a resposta é `200` com `events: []`; nenhum dado de `TN-B` é retornado ou revelado.
6. **Dado** a query string contém `org_id=TN-B`, **Quando** a consulta é feita, **Então** o serviço responde `400` e não usa o valor; `org_id` não é parâmetro aceito da API.
7. **Dado** duas organizações com eventos que compartilham o mesmo `correlation_id` ou `processing_code`, **Quando** cada tenant consulta, **Então** cada um recebe somente os próprios eventos.
8. **Dado** um teste unitário do repositório com `org_id` obrigatório, **Quando** o filtro chega vazio ao repositório, **Então** a consulta falha (erro de validação), sem executar `SELECT` sem escopo de tenant.

---

### US3 — Receber todas as entries de cada evento (Prioridade: P1)

Como usuário, quero que cada evento retornado traga todas as suas entries contábeis, sem truncamento, para conferir os lançamentos completos.

**Por que esta prioridade**: um evento sem todas as entries é inutilizável para auditoria e conciliação.

**Teste independente**: criar (via fixture/banco de teste) eventos com 0, 1 e N entries e verificar que a lista devolve, em cada item, exatamente as entries daquele evento.

**Cenários de aceitação**:

1. **Dado** um evento com 3 entries, **Quando** ele aparece na listagem, **Então** `entries` contém as 3 entries com `entry_type_id`, `amount`, `debit_account`, `credit_account` e `description`.
2. **Dado** um evento sem entries, **Quando** ele aparece na listagem, **Então** `entries` é `[]` (nunca `null`).
3. **Dado** vários eventos com entries, **Quando** a listagem é montada, **Então** cada entry é associada apenas ao seu `event_id`, sem misturar entries entre eventos.
4. **Dado** um evento com entries de vários `entry_type_id`, **Quando** a resposta é montada, **Então** as entries aparecem ordenadas por `entry_type_id ASC`.
5. **Dado** valores decimais com precisão de 15 casas, **Quando** a resposta é serializada, **Então** a representação decimal é preservada sem conversão para `float64`, como no `CreateEvent`.
6. **Dado** N eventos retornados, **Quando** o repositório carrega as entries, **Então** ele evita N+1 consultas (no máximo 1 query para eventos + 1 query em lote para entries).

---

### Casos Limite

- `from == to` é um intervalo válido de um instante; retorna eventos com `created_at` exatamente igual.
- O limite é de **3 meses de calendário**: `from=2026-01-31T10:00:00Z` aceita até `2026-04-30T10:00:00Z`; `to` posterior é rejeitado com `400`. Anos bissextos e mudança de fuso são normalizados para UTC antes da comparação.
- `from` e `to` com offset de fuso (ex.: `-03:00`) são aceitos e convertidos para UTC para validação e consulta.
- Linhas legadas com `created_at IS NULL` não são retornadas por uma consulta com intervalo obrigatório.
- `correlation_id` e `processing_code` são filtros de igualdade exata; caracteres como `%` e `_` são tratados literalmente (consulta parametrizada), não como curingas de `LIKE`.
- `correlation_id` não é único por si só (pode haver mais de um evento com o mesmo valor); o filtro retorna todos os eventos que casarem, respeitados tenant, período e paginação.
- `limit` padrão é 50 e máximo 200; `offset` padrão é 0. Valores fora desses limites retornam `400`.
- Requisição repetindo o mesmo parâmetro de filtro: o serviço usa um único valor de forma determinística (o primeiro valor da query string), sem concatenar nem criar filtro alternativo.
- `x-cid` ausente é gerado como UUID e propagado ao span/log, como nas demais rotas; `x-cid` presente é reutilizado.
- Falha de conexão/consulta no MySQL retorna `500` com `{"message": "internal server error"}` e registra o erro real apenas em log/span; nenhum detalhe de SQL ou de dados de outro tenant é exposto.
- A rota é somente leitura: não altera `event`/`entry` e não publica nada no SNS.

## Requisitos *(obrigatório)*

### Requisitos Funcionais

- **FR-001**: O sistema DEVE expor `GET /v1/ledger/events` no adaptador HTTP, somente leitura, usando o mesmo prefixo/versionamento do `POST /v1/ledger/events`.
- **FR-002**: A consulta DEVE aceitar os filtros opcionais `correlation_id` (string), `processing_code` (string), `program_id` (inteiro > 0) e `account_id` (inteiro > 0), combinados com `AND`.
- **FR-003**: A consulta DEVE exigir `from` e `to` em RFC3339, interpretados em UTC, aplicados de forma inclusiva em `event.created_at` (`created_at >= from AND created_at <= to`).
- **FR-004**: O sistema DEVE rejeitar com `400` intervalo inválido: ausência de `from`/`to`, formato inválido, `from > to` ou `to > from + 3 meses de calendário`.
- **FR-005**: O sistema NÃO DEVE aceitar `org_id` como parâmetro de query; se `org_id` for enviado na query string, a resposta DEVE ser `400`.
- **FR-006**: O `org_id` da consulta DEVE vir exclusivamente do header confiável `x-tenant` (injetado pelo Kong a partir do JWT); o repositório DEVE aplicar `org_id = ?` em toda consulta e falhar se o valor estiver vazio.
- **FR-007**: A rota DEVE permanecer autenticada na borda pelo Kong (JWT Bearer, validação de `iss`/`exp`) e NÃO DEVE constar em `SkipPaths` do middleware de autenticação; ausência de `x-tenant` no serviço DEVE retornar `401`.
- **FR-008**: A consulta DEVE retornar `200` com um objeto contendo `events` (lista, nunca `null`) e `pagination`; cada evento DEVE conter `event_id`, `correlation_id`, `org_id`, `processing_code`, `program_id`, `account_id`, `description`, `producer`, `created_at` e `entries`.
- **FR-009**: Cada evento DEVE trazer **todas** as suas entries (`entry_type_id`, `amount`, `debit_account`, `credit_account`, `description`), ordenadas por `entry_type_id ASC`; evento sem entries retorna `entries: []`.
- **FR-010**: Os eventos DEVEM ser ordenados por `created_at DESC, event_id DESC`; entries DEVEM ser carregadas em lote para evitar N+1.
- **FR-011**: A consulta DEVE aceitar paginação `limit` (padrão 50, máximo 200) e `offset` (padrão 0, mínimo 0); retornar `pagination: {limit, offset, has_more}` e rejeitar valores inválidos com `400`.
- **FR-012**: Erros de validação DEVEM retornar `400` com `{"message": "..."}`; falhas de infraestrutura DEVEM retornar `500` com `{"message": "internal server error"}`, sem vazar detalhes internos.
- **FR-013**: A consulta DEVE permanecer na topologia hexagonal: porta de entrada `EventUseCase.ListEvents`, filtro de domínio validado no core (incluindo escopo de tenant e limite de 3 meses), porta de saída `EventRepository.ListEvents`; o core NÃO DEVE importar Echo, MySQL, `config` ou adapters.
- **FR-014**: O adaptador MySQL DEVE executar a consulta parametrizada com `org_id` e `created_at` sempre presentes no `WHERE`, usar índice adequado em `event` e carregar entries em lote; o DDL de índice DEVE ser atualizado nos arquivos de schema versionados (`scripts/sql/init.sql` e `scripts/k8s/configmap.yaml`).
- **FR-015**: A consulta DEVE registrar span (`Service::ListEvents`, `Repository::ListEvents`) e log estruturado com `cid`, `org_id`, filtros aplicados e quantidade de eventos retornados.
- **FR-016**: O contrato HTTP (`api/openapi.yaml`), `README.md`, `AGENTS.md`, `docs/specs/platform.md`, `docs/specs/README.md` e `docs/model/` afetados DEVEM ser atualizados na mesma mudança de código; mocks de portas DEVEM ser regenerados com `go generate`.
- **FR-017**: A suíte DEVE cobrir handler (com fake de `EventUseCase`), caso de uso (com mocks/fakes) e repositório (SQL/contrato) incluindo os cenários de isolamento entre tenants, validação de período e completude das entries.

### Entidades e Contratos

#### Query string — `GET /v1/ledger/events`

| Parâmetro | Tipo | Obrigatório | Regra |
|---|---|---|---|
| `from` | string RFC3339 | sim | Início inclusivo de `event.created_at`; convertido para UTC |
| `to` | string RFC3339 | sim | Fim inclusivo de `event.created_at`; `from <= to <= from + 3 meses` |
| `correlation_id` | string | não | Igualdade exata |
| `processing_code` | string | não | Igualdade exata |
| `program_id` | int64 | não | Deve ser `> 0` |
| `account_id` | int64 | não | Deve ser `> 0` |
| `limit` | int | não | Padrão `50`; faixa `1..200` |
| `offset` | int | não | Padrão `0`; `>= 0` |

Headers: `Authorization: Bearer <jwt>` (via Kong), `x-tenant` (injetado pelo Kong; obrigatório no serviço), `x-cid` (opcional; gerado quando ausente). `org_id` é proibido na query string.

#### Resposta — `200 OK`

```json
{
  "events": [
    {
      "event_id": "9f1d3c5a-7b2e-4c8a-9d10-123456789abc",
      "correlation_id": "3bd713ad-4ffd-93d5-9eaa-2c52f59582e0",
      "org_id": "TN-77add76c-e395-446b-b306-1a0f9cb99a31",
      "processing_code": "101",
      "program_id": 401,
      "account_id": 123,
      "description": "Compra a vista",
      "producer": "balances",
      "created_at": "2026-12-19T12:00:00Z",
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

#### Domínio e portas

- `domain.EventFilter`: `OrgID`, `CorrelationID`, `ProcessingCode`, `ProgramID *int64`, `AccountID *int64`, `From`, `To`, `Limit`, `Offset`; validação no domínio (`OrgID` obrigatório, datas obrigatórias, `From <= To`, `To <= From + 3 meses`, inteiros positivos, `Limit`/`Offset` no range).
- `ports.EventUseCase`: adicionar `ListEvents(ctx, cid, orgID string, filter domain.EventFilter) ([]domain.Event, bool, error)` (lista de eventos + `hasMore`).
- `ports.EventRepository`: adicionar `ListEvents(ctx, cid string, filter domain.EventFilter) ([]domain.Event, bool, error)`.
- O repositório busca eventos com `LIMIT limit+1` para calcular `has_more` e carrega as entries dos eventos retornados em uma segunda consulta agrupada por `event_id`.

#### Erros

| Situação | Status | Corpo |
|---|---|---|
| JWT ausente/inválido/expirado (Kong) | `401` | resposta do gateway |
| `x-tenant` ausente no serviço | `401` | `{"message": "..."}` |
| `org_id` na query ou filtro inválido | `400` | `{"message": "..."}` |
| `from`/`to` ausente, inválido, invertido ou acima de 3 meses | `400` | `{"message": "..."}` |
| `limit`/`offset`/IDs inválidos | `400` | `{"message": "..."}` |
| Falha no MySQL | `500` | `{"message": "internal server error"}` |

### Requisitos Não Funcionais

- **NFR-001**: A consulta deve usar índice em `event(org_id, created_at)` para o caminho principal; filtros adicionais podem ser combinados na mesma consulta, sem `SELECT *` desnecessário e sem N+1 em `entry`.
- **NFR-002**: Nenhum valor de filtro deve ser interpolado na string SQL; toda consulta usa placeholders (`?`).
- **NFR-003**: A resposta não deve expor dados de outra organização, detalhes de SQL, stack trace ou erro de driver.
- **NFR-004**: O comportamento existente do `POST /v1/ledger/events` e dos health checks permanece inalterado.
- **NFR-005**: A suíte continua determinística e sem Docker/LocalStack/MySQL externo (`go test ./...`), usando mocks/fakes e `httptest`.

## Critérios de Sucesso

- **SC-001**: 100% das consultas executadas pelo repositório incluem `org_id = ?` derivado de `x-tenant`; nenhum cenário de teste consegue retornar evento de outra organização.
- **SC-002**: 100% das chamadas sem autenticação (sem JWT via Kong ou sem `x-tenant` no serviço) são rejeitadas com `401` e não consultam o banco.
- **SC-003**: Consultas com intervalo acima de 3 meses, invertido, ausente ou com datas inválidas retornam `400` em 100% dos casos; intervalo no limite exato de 3 meses é aceito.
- **SC-004**: Cada evento retornado contém exatamente todas as suas entries, sem truncamento, mistura entre eventos ou N+1 queries (no máximo 2 queries por página).
- **SC-005**: Todos os filtros funcionam isoladamente e combinados com `AND`, com ordenação determinística e paginação consistente.
- **SC-006**: `go test ./...`, `go build ./...`, `go vet ./...` e `make arch-check` passam, e `api/openapi.yaml` descreve a nova rota com todos os parâmetros, respostas e o esquema de resposta.

## Diagramas

### Sequência — consulta autenticada com isolamento por tenant

```mermaid
sequenceDiagram
    autonumber
    participant C as Cliente
    participant K as Kong (JWT)
    participant H as Handler GET /v1/ledger/events
    participant S as Service.ListEvents
    participant R as Repository.ListEvents
    participant D as MySQL

    C->>K: GET /v1/ledger/events?from&to&filtros<br/>Authorization: Bearer jwt
    alt JWT inválido ou ausente
        K-->>C: 401
    else JWT válido
        K->>H: encaminha removendo x-tenant do cliente<br/>e injetando x-tenant do consumidor
        H->>H: valida query string (org_id proibido)
        alt parâmetros inválidos ou período > 3 meses
            H-->>C: 400 {message}
        else válido
            H->>S: ListEvents(cid, x-tenant, filtro)
            S->>S: valida org_id e filtro
            S->>R: ListEvents(cid, filtro com OrgID)
            R->>D: SELECT eventos WHERE org_id=? AND created_at BETWEEN ? AND ? [filtros] ORDER BY created_at DESC, event_id DESC LIMIT ? OFFSET ?
            D-->>R: eventos (+1 para has_more)
            R->>D: SELECT entries WHERE event_id IN (...)
            D-->>R: entries
            R-->>S: eventos + entries + hasMore
            S-->>H: resultado
            H-->>C: 200 {events, pagination}
        end
    end
```

### Fluxo — validação e escopo da consulta

```mermaid
flowchart TD
    A[GET /v1/ledger/events] --> B{x-tenant presente?}
    B -- não --> E401[401 unauthorized]
    B -- sim --> C{org_id na query?}
    C -- sim --> E400[400 bad request]
    C -- não --> D{from/to presentes e RFC3339?}
    D -- não --> E400
    D -- sim --> F{from <= to e to <= from + 3 meses?}
    F -- não --> E400
    F -- sim --> G{filtros e paginação válidos?}
    G -- não --> E400
    G -- sim --> H[Consultar eventos com org_id = x-tenant]
    H --> I[Carregar todas as entries em lote]
    I --> J[200 events + pagination]
```

## Decisões Adotadas na Revisão

1. **Rota**: `GET /v1/ledger/events` (mesmo recurso do `POST`), em vez de `/v1/ledger/events/list` ou `/v1/ledger/events/search`.
2. **Datas**: `from` e `to` obrigatórios em RFC3339, inclusivos, com máximo de **3 meses de calendário** (e não 90 dias fixos).
3. **Paginação**: `limit` padrão 50/máximo 200 e `offset`, com `pagination.has_more`; remover ou trocar por cursor se preferir.
4. **`correlation_id` na resposta**: incluído no item da listagem (o `POST` atual não o retorna); confirmar se deve aparecer.
5. **Isolamento**: `org_id` na query retorna `400`; tentativa de consultar filtros de outra org retorna `200` com lista vazia, sem revelar existência de dados.
6. **Autenticação**: mantém o desenho atual da plataforma — JWT validado no Kong e `x-tenant` reinjetado; o serviço não valida JWT diretamente.
7. **Ordenação**: mais recentes primeiro (`created_at DESC, event_id DESC`), com entries por `entry_type_id ASC`.
