# Build + testes dentro do container (go test roda no stage builder).
FROM golang:1.23-alpine AS builder
WORKDIR /app
COPY go.mod ./
COPY *.go ./
RUN go vet ./... && go test ./... && CGO_ENABLED=0 go build -o /estoqueapi .

FROM alpine:3.20
COPY --from=builder /estoqueapi /estoqueapi
ENV PORTA=8080 DADOS_CAMINHO=/dados/itens.json
EXPOSE 8080
CMD ["/estoqueapi"]
