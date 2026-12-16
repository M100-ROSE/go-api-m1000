package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
)

type Servidor struct {
	loja *Loja
}

func escreverJSON(w http.ResponseWriter, status int, valor any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(valor)
}

func escreverErro(w http.ResponseWriter, status int, mensagem string) {
	escreverJSON(w, status, map[string]string{"erro": mensagem})
}

func (s *Servidor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	caminho := r.URL.Path
	switch {
	case caminho == "/saude" && r.Method == http.MethodGet:
		escreverJSON(w, http.StatusOK, map[string]string{
			"status": "ok", "servico": "go-api-m1000", "linguagem": "Go",
		})
	case caminho == "/resumo" && r.Method == http.MethodGet:
		escreverJSON(w, http.StatusOK, s.loja.Resumir())
	case caminho == "/itens" && r.Method == http.MethodGet:
		itens := s.loja.Listar(r.URL.Query().Get("categoria"), r.URL.Query().Get("busca"))
		escreverJSON(w, http.StatusOK, map[string]any{"itens": itens, "total": len(itens)})
	case caminho == "/itens" && r.Method == http.MethodPost:
		s.criar(w, r)
	case strings.HasPrefix(caminho, "/itens/"):
		s.porID(w, r, strings.TrimPrefix(caminho, "/itens/"))
	default:
		escreverErro(w, http.StatusNotFound, "rota não encontrada")
	}
}

func decodificar(w http.ResponseWriter, r *http.Request) (ItemEntrada, bool) {
	var entrada ItemEntrada
	dec := json.NewDecoder(r.Body)
	if erro := dec.Decode(&entrada); erro != nil {
		escreverErro(w, http.StatusBadRequest, "JSON inválido no corpo da requisição")
		return entrada, false
	}
	return entrada, true
}

func (s *Servidor) criar(w http.ResponseWriter, r *http.Request) {
	entrada, ok := decodificar(w, r)
	if !ok {
		return
	}
	item, erro := s.loja.Criar(entrada)
	if erro != nil {
		escreverErro(w, http.StatusBadRequest, erro.Error())
		return
	}
	escreverJSON(w, http.StatusCreated, item)
}

func (s *Servidor) porID(w http.ResponseWriter, r *http.Request, idTexto string) {
	id, erro := strconv.ParseInt(idTexto, 10, 64)
	if erro != nil {
		escreverErro(w, http.StatusNotFound, "item não encontrado")
		return
	}
	switch r.Method {
	case http.MethodGet:
		item, encontrado := s.loja.Buscar(id)
		if !encontrado {
			escreverErro(w, http.StatusNotFound, "item não encontrado")
			return
		}
		escreverJSON(w, http.StatusOK, item)
	case http.MethodPut:
		entrada, ok := decodificar(w, r)
		if !ok {
			return
		}
		item, erro := s.loja.Atualizar(id, entrada)
		if erro == ErrNaoEncontrado {
			escreverErro(w, http.StatusNotFound, "item não encontrado")
			return
		}
		if erro != nil {
			escreverErro(w, http.StatusBadRequest, erro.Error())
			return
		}
		escreverJSON(w, http.StatusOK, item)
	case http.MethodDelete:
		if !s.loja.Remover(id) {
			escreverErro(w, http.StatusNotFound, "item não encontrado")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		escreverErro(w, http.StatusMethodNotAllowed, "método não permitido")
	}
}

func main() {
	porta := os.Getenv("PORTA")
	if porta == "" {
		porta = "8080"
	}
	caminhoDados := os.Getenv("DADOS_CAMINHO")
	if caminhoDados == "" {
		caminhoDados = "dados.json"
	}
	loja, erro := NovaLoja(caminhoDados)
	if erro != nil {
		log.Fatalf("erro ao abrir a loja: %v", erro)
	}
	servidor := &Servidor{loja: loja}
	log.Printf("go-api-m1000 ouvindo em :%s (dados: %s)", porta, caminhoDados)
	log.Fatal(http.ListenAndServe(":"+porta, servidor))
}
