# 🐹 Go API M-1000 — HTTP com Docker

API de estoque em **Go puro (somente biblioteca padrão)**, sem dependências externas: roteamento manual com `net/http`, persistência em JSON com mutex e testes com `httptest`.

## Recursos

- CRUD de itens (`nome`, `categoria`, `precoCentavos`, `estoque`) com validação.
- `GET /itens?categoria=&busca=`, `GET /itens/{id}`, `POST`, `PUT`, `DELETE`.
- `GET /resumo`: total de itens, valor em estoque e agrupamento por categoria.
- `GET /saude` para verificação rápida.
- Persistência automática em arquivo JSON (`DADOS_CAMINHO`).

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
- `Dockerfile` — build multi-stage (testa no builder, imagem final Alpine)
