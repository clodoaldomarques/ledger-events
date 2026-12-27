# Modelo — diagramas estruturais

Este diretório guarda os diagramas **estruturais** do projeto: C4 (contexto, container, componente), modelo de domínio e DER.

Diagramas aqui são **projeções**, não fontes. Cada arquivo declara no cabeçalho quem é o dono (`owner`), de onde a informação vem (`source`) e em que commit foi revisado (`revisado`). A regra está na [constituição](../specs/constitution.md), princípio VIII.

Diagramas de **comportamento** (sequência, estados, fluxo de um requisito) não ficam aqui: vivem em bloco `mermaid` dentro do `spec.md`, ao lado do requisito que ilustram. Exceção: quando a notação for BPMN — XML com DI, que não cabe num bloco Mermaid — o arquivo fica em `bpmn/` e é referenciado pela spec.

## Índice

| Arquivo | Nível | Dono | Fonte da verdade | Atualizar quando |
|---|---|---|---|---|
| `01 - C4 - Context.mmd` | C4 Contexto | `001-criacao-de-eventos` (FR-001, FR-010) + `platform.md` | atores e integrações descritos em `001/spec.md` e `platform.md` | entra ou sai sistema externo, ator ou protocolo |
| `02 - C4 - Container.mmd` | C4 Container | `003-configuracao-e-infraestrutura` (FR-004) + `platform.md` | `docker-compose.yaml`, `scripts/k8s/`, `scripts/terraform/` | muda dependência de infraestrutura |
| `03 - C4 - Domain.mmd` | Modelo de domínio | `001-criacao-de-eventos` (Entidades Principais) + `006-consulta-de-eventos` (FR-002..FR-011) + `balances-api/006-account-id-uuid-breaking` (FR-019) | `internal/core/ledger/domain/` | muda entidade, campo ou regra de domínio |
| `04 - C4 - Component.mmd` | C4 Componente | `005-hexagonal-adapters` (FR-001..FR-006) + `006-consulta-de-eventos` (FR-013) | `internal/core/ledger/ports/`, `internal/adapters/`, `cmd/main.go` | muda porta, adapter ou fiação |
| `05 - DER.mmd` | DER | `platform.md` + `003-configuracao-e-infraestrutura` (FR-005) + `006-consulta-de-eventos` (FR-014) + `balances-api/006-account-id-uuid-breaking` (FR-019) | `scripts/sql/init.sql` | muda o DDL |
| `bpmn/ledger-events.bpmn` | BPMN (processo do serviço) | `001-criacao-de-eventos` (FR-001..FR-011) | `internal/core/ledger/application/services.go`, `internal/adapters/**` | muda passo, gateway ou contrato externo |

O `02` é uma view **de sistema**, não deste repositório: dos containers desenhados, apenas `accounting_events` corresponde ao `ledger-events`. Os workers, filas SQS e o serviço de roteiros são sistemas vizinhos citados para dar contexto.

## BPMN

BPMN modela **processo**, não estrutura: não substitui o C4 e não é convertido em FR linha a linha.

- `bpmn/ledger-events.bpmn` — pool **caixa-branca** do `ledger-events`; `ledger-config` e os consumidores do SNS aparecem como pools **caixa-preta**. Um pool por participante, `sequenceFlow` dentro do pool, `messageFlow` entre pools.
- Um BPMN de serviço mostra o interior apenas do pool que o repositório possui. O processo ponta a ponta dos três serviços é outro arquivo, com dono próprio (spec de integração).
- Abra com bpmn.io, Camunda Modeler ou a extensão BPMN do VS Code. `make diagrams` não renderiza `.bpmn`.

## Revisão `account_id` UUID

Os diagramas `03 - C4 - Domain.mmd` e `05 - DER.mmd` foram revisados em 2026-12-27 para a migração `006-account-id-uuid-breaking`: `Event.AccountID`/`EventFilter.AccountID` são `string`/`string*` e `event.account_id` é `varchar(36)` no DER (conferido contra `scripts/sql/init.sql`). Cabeçalhos `owner`, `source` e `revisado` atualizados nessa mesma data.

## Convenção de cabeçalho

Todo `.mmd` começa com três comentários:

```text
%% owner: spec 005-hexagonal-adapters (FR-001..FR-006)
%% source: internal/core/ledger/ports/, internal/adapters/, cmd/main.go
%% revisado: 6db394a (2026-11-29)
```

- `owner` — a spec (e o requisito) que responde por aquele diagrama. Sem dono, o diagrama é candidato a remoção.
- `source` — o arquivo ou DDL do qual o desenho é derivado. É o que se consulta para saber se o diagrama está correto.
- `revisado` — último commit em que o diagrama foi conferido contra a fonte.

## Renderização

```bash
make diagrams        # gera docs/model/build/*.svg
make diagrams-clean  # remove docs/model/build/
```

O alvo usa o [mermaid-cli](https://github.com/mermaid-js/mermaid-cli) local quando disponível:

```bash
npm install -g @mermaid-js/mermaid-cli
```

Sem `mmdc`, ele cai para a imagem Docker `minlag/mermaid-cli` (nada a instalar além do Docker). Se nenhum dos dois existir, o alvo falha com a instrução de instalação.

A saída em `docs/model/build/` é ignorada pelo git. O GitHub e o GitLab renderizam `.mmd` e blocos `mermaid` nativamente; o SVG existe só para slides, PDF e ferramentas que não renderizam Mermaid.

## Apresentações

O deck deve ser montado a partir destes arquivos, não redesenhado. Exporte o SVG com `make diagrams` e cite o commit no rodapé do slide. Um diagrama desenhado só para a apresentação vira a versão que as pessoas lembram, enquanto a spec vira a versão que ninguém lê — exatamente o que o fluxo de specs tenta evitar.

## Checklist ao alterar um diagrama

1. Alterou o código ou o DDL? Atualize o `.mmd` correspondente na mesma alteração.
2. Atualizou o `.mmd`? Atualize o campo `revisado` e, se o dono mudou, o `owner`.
3. O diagrama é novo? Adicione a linha no índice acima e a referência na seção **Diagramas** da spec dona.
4. O diagrama ficou sem uso? Remova o arquivo, a linha do índice e a referência na spec. Placeholder versionado é pior que ausência: parece cobertura.
