# 🐹 Go API M-1000 — HTTP com Docker

API de estoque em **Go puro (somente biblioteca padrão)**, sem dependências externas: roteamento manual com `net/http`, persistência em JSON com mutex e testes com `httptest`.

## Recursos

- CRUD de itens (`nome`, `categoria`, `precoCentavos`, `estoque`) com validação.
- `GET /itens?categoria=&busca=`, `GET /itens/{id}`, `POST`, `PUT`, `DELETE`.
- `GET /resumo`: total de itens, valor em estoque e agrupamento por categoria.
- Movimentações de estoque (entrada/saída) com histórico por item e global.
- `GET /saude` para verificação rápida.
- Persistência automática em arquivo JSON (`DADOS_CAMINHO`).

## Novidades

Movimentações de estoque: cada entrada ou saída gera um registro imutável
(`id`, `itemId`, `tipo`, `quantidade`, `motivo`, `criadoEm`) e ajusta o
estoque do item na mesma operação.

```bash
# Entrada de 5 unidades no item 1 (soma ao estoque)
curl -i -X POST localhost:8080/itens/1/movimentacoes \
  -H 'Content-Type: application/json' \
  -d '{"tipo":"entrada","quantidade":5,"motivo":"compra do fornecedor"}'
# HTTP/1.1 201 Created  →  {"id":1,"itemId":1,"tipo":"entrada","quantidade":5,...}

# Saída de 2 unidades no item 1 (subtrai do estoque; motivo é opcional)
curl -i -X POST localhost:8080/itens/1/movimentacoes \
  -H 'Content-Type: application/json' \
  -d '{"tipo":"saida","quantidade":2}'
# HTTP/1.1 201 Created

# Saída maior que o estoque: 422 e nada é alterado (estoque e histórico intactos)
curl -i -X POST localhost:8080/itens/1/movimentacoes \
  -H 'Content-Type: application/json' \
  -d '{"tipo":"saida","quantidade":999}'
# HTTP/1.1 422 Unprocessable Entity  →  {"erro":"estoque insuficiente para a saída solicitada"}

# Histórico do item (mais recente primeiro) e listagem global com filtros
curl 'localhost:8080/itens/1/movimentacoes'
curl 'localhost:8080/movimentacoes?tipo=entrada&itemId=1'

# Resumo de movimentações do mês (padrão: mês corrente, UTC) e o /resumo,
# que agora inclui entradasMesCorrente/saidasMesCorrente (soma em unidades)
curl 'localhost:8080/resumo/movimentacoes?mes=2026-12'
# → {"mes":"2026-12","entradas":5,"saidas":2,"liquido":3,"totalMovimentacoes":2}
curl localhost:8080/resumo
```

Contrato das novas rotas:

- `POST /itens/{id}/movimentacoes` — corpo `{"tipo":"entrada"|"saida","quantidade":>0,"motivo":"..."}`;
  `201` com a movimentação criada; `400` para JSON/tipo/quantidade inválidos;
  `404` se o item não existir; `422` se a saída passar do estoque.
- `GET /itens/{id}/movimentacoes` — `{"movimentacoes":[...],"total":N}`, mais recente primeiro; `404` se o item não existir.
- `GET /movimentacoes?tipo=&itemId=` — listagem global com os mesmos filtros opcionais
  (um `itemId` inexistente apenas retorna lista vazia; `tipo`/`itemId` malformados são `400`).
- `GET /resumo/movimentacoes?mes=AAAA-MM` — totais do mês em unidades (`entradas`, `saidas`, `liquido = entradas - saidas`);
  sem `mes`, usa o mês corrente; formato inválido é `400`.

Regra de consistência: o ajuste de estoque e o registro da movimentação acontecem
sob o mesmo mutex da loja, com a validação de estoque antes de qualquer mutação —
uma saída sem estoque (`422`) não altera estoque nem histórico, e se a gravação
em disco falhar, ambos são revertidos em memória. A persistência continua no
mesmo arquivo JSON, agora no formato `{"itens":[...],"movimentacoes":[...]}`;
arquivos antigos (array puro de itens) continuam sendo carregados normalmente.

## Rodar com Docker (recomendado)

```bash
docker build -t go-api-m1000 .
docker run --rm -p 8080:8080 -v estoque-dados:/dados go-api-m1000
# ou:
docker compose up --build
```

Os **testes rodam durante o build** da imagem (`go vet` + `go test` no stage builder); se um teste falhar, a imagem não é gerada.

## Rodar sem Docker (com Go instalado)

```bash
go test ./...
go run .
curl localhost:8080/saude
```

## Estrutura

- `main.go` — servidor HTTP e rotas
- `store.go` — loja em memória com persistência JSON e regras de negócio
- `main_test.go` — testes de integração HTTP com `httptest`
- `movimentacoes_test.go` — testes de movimentações, filtros, resumo e compatibilidade do arquivo legado
- `Dockerfile` — build multi-stage (testa no builder, imagem final Alpine)
