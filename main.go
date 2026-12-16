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
	case caminho == "/resumo/movimentacoes" && r.Method == http.MethodGet:
		resumo, erro := s.loja.ResumirMovimentacoes(r.URL.Query().Get("mes"))
		if erro != nil {
			escreverErro(w, http.StatusBadRequest, erro.Error())
			return
		}
		escreverJSON(w, http.StatusOK, resumo)
	case caminho == "/movimentacoes" && r.Method == http.MethodGet:
		s.movimentacoesGlobais(w, r)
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

func decodificarMovimentacao(w http.ResponseWriter, r *http.Request) (MovimentacaoEntrada, bool) {
	var entrada MovimentacaoEntrada
	dec := json.NewDecoder(r.Body)
	if erro := dec.Decode(&entrada); erro != nil {
		escreverErro(w, http.StatusBadRequest, "JSON inválido no corpo da requisição")
		return entrada, false
	}
	return entrada, true
}

func (s *Servidor) movimentacoesGlobais(w http.ResponseWriter, r *http.Request) {
	consulta := r.URL.Query()
	var itemID int64
	if texto := consulta.Get("itemId"); texto != "" {
		id, erro := strconv.ParseInt(texto, 10, 64)
		if erro != nil || id <= 0 {
			escreverErro(w, http.StatusBadRequest, "itemId deve ser um número inteiro maior que zero")
			return
		}
		itemID = id
	}
	movimentacoes, erro := s.loja.ListarMovimentacoesGlobais(consulta.Get("tipo"), itemID)
	if erro != nil {
		escreverErro(w, http.StatusBadRequest, erro.Error())
		return
	}
	escreverJSON(w, http.StatusOK, map[string]any{"movimentacoes": movimentacoes, "total": len(movimentacoes)})
}

// movimentacoesDoItem atende /itens/{id}/movimentacoes (parte após o id).
func (s *Servidor) movimentacoesDoItem(w http.ResponseWriter, r *http.Request, itemID int64) {
	switch r.Method {
	case http.MethodGet:
		movimentacoes, erro := s.loja.ListarMovimentacoes(itemID)
		if erro == ErrNaoEncontrado {
			escreverErro(w, http.StatusNotFound, "item não encontrado")
			return
		}
		if erro != nil {
			escreverErro(w, http.StatusBadRequest, erro.Error())
			return
		}
		escreverJSON(w, http.StatusOK, map[string]any{"movimentacoes": movimentacoes, "total": len(movimentacoes)})
	case http.MethodPost:
		entrada, ok := decodificarMovimentacao(w, r)
		if !ok {
			return
		}
		movimentacao, erro := s.loja.RegistrarMovimentacao(itemID, entrada)
		if erro == ErrNaoEncontrado {
			escreverErro(w, http.StatusNotFound, "item não encontrado")
			return
		}
		if erro == ErrEstoqueInsuficiente {
			escreverErro(w, http.StatusUnprocessableEntity, erro.Error())
			return
		}
		if erro != nil {
			escreverErro(w, http.StatusBadRequest, erro.Error())
			return
		}
		escreverJSON(w, http.StatusCreated, movimentacao)
	default:
		escreverErro(w, http.StatusMethodNotAllowed, "método não permitido")
	}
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
	// idTexto pode ser apenas o id ("1") ou o id seguido de um
	// subcaminho ("1/movimentacoes").
	partes := strings.Split(idTexto, "/")
	id, erro := strconv.ParseInt(partes[0], 10, 64)
	if erro != nil {
		escreverErro(w, http.StatusNotFound, "item não encontrado")
		return
	}
	if len(partes) == 2 {
		if partes[1] != "movimentacoes" {
			escreverErro(w, http.StatusNotFound, "rota não encontrada")
			return
		}
		s.movimentacoesDoItem(w, r, id)
		return
	}
	if len(partes) != 1 {
		escreverErro(w, http.StatusNotFound, "rota não encontrada")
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
