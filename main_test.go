package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func novoServidor(t *testing.T) *httptest.Server {
	t.Helper()
	loja, erro := NovaLoja(filepath.Join(t.TempDir(), "dados.json"))
	if erro != nil {
		t.Fatalf("NovaLoja: %v", erro)
	}
	return httptest.NewServer(&Servidor{loja: loja})
}

func postar(t *testing.T, url string, corpo string) (*http.Response, map[string]any) {
	t.Helper()
	resp, erro := http.Post(url+"/itens", "application/json", bytes.NewBufferString(corpo))
	if erro != nil {
		t.Fatalf("POST /itens: %v", erro)
	}
	defer resp.Body.Close()
	var dados map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&dados)
	return resp, dados
}

func TestSaudeECrudCompleto(t *testing.T) {
	srv := novoServidor(t)
	defer srv.Close()

	resp, _ := http.Get(srv.URL + "/saude")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /saude = %d, esperado 200", resp.StatusCode)
	}
	resp.Body.Close()

	respPost, criado := postar(t, srv.URL, `{"nome":"Teclado","categoria":"perifericos","precoCentavos":34990,"estoque":3}`)
	if respPost.StatusCode != http.StatusCreated {
		t.Fatalf("POST /itens = %d, esperado 201", respPost.StatusCode)
	}
	idFloat, ok := criado["id"].(float64)
	if !ok || idFloat != 1 {
		t.Fatalf("id inesperado: %v", criado["id"])
	}

	respGet, _ := http.Get(srv.URL + "/itens/1")
	if respGet.StatusCode != http.StatusOK {
		t.Fatalf("GET /itens/1 = %d", respGet.StatusCode)
	}
	respGet.Body.Close()

	// resumo: 3 * 34990 = 104970
	respResumo, _ := http.Get(srv.URL + "/resumo")
	if respResumo.StatusCode != http.StatusOK {
		t.Fatalf("GET /resumo = %d", respResumo.StatusCode)
	}
	var resumo Resumo
	_ = json.NewDecoder(respResumo.Body).Decode(&resumo)
	respResumo.Body.Close()
	if resumo.TotalItens != 1 || resumo.ValorEstoqueCentavos != 104970 {
		t.Fatalf("resumo inesperado: %+v", resumo)
	}
	if len(resumo.PorCategoria) != 1 || resumo.PorCategoria[0].Categoria != "perifericos" {
		t.Fatalf("porCategoria inesperada: %+v", resumo.PorCategoria)
	}
}

func TestValidacoesE404(t *testing.T) {
	srv := novoServidor(t)
	defer srv.Close()

	resp, _ := postar(t, srv.URL, `{"nome":"","precoCentavos":100,"estoque":1}`)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("nome vazio deveria ser 400, veio %d", resp.StatusCode)
	}
	resp, _ = postar(t, srv.URL, `{"nome":"X","precoCentavos":0,"estoque":1}`)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("preço zero deveria ser 400, veio %d", resp.StatusCode)
	}

	respGet, _ := http.Get(srv.URL + "/itens/999")
	if respGet.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /itens/999 = %d, esperado 404", respGet.StatusCode)
	}
	respGet.Body.Close()
}

func TestAtualizarRemoverEFiltros(t *testing.T) {
	srv := novoServidor(t)
	defer srv.Close()

	postar(t, srv.URL, `{"nome":"Mouse","categoria":"perifericos","precoCentavos":12990,"estoque":5}`)
	postar(t, srv.URL, `{"nome":"SSD 1TB","categoria":"componentes","precoCentavos":44990,"estoque":2}`)

	req, _ := http.NewRequest(http.MethodPut, srv.URL+"/itens/1", bytes.NewBufferString(`{"nome":"Mouse Pro","categoria":"perifericos","precoCentavos":15990,"estoque":4}`))
	req.Header.Set("Content-Type", "application/json")
	resp, erro := http.DefaultClient.Do(req)
	if erro != nil {
		t.Fatalf("PUT: %v", erro)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /itens/1 = %d", resp.StatusCode)
	}
	resp.Body.Close()

	respLista, _ := http.Get(srv.URL + "/itens?categoria=componentes")
	var lista struct {
		Itens []Item `json:"itens"`
		Total int    `json:"total"`
	}
	_ = json.NewDecoder(respLista.Body).Decode(&lista)
	respLista.Body.Close()
	if lista.Total != 1 || lista.Itens[0].Nome != "SSD 1TB" {
		t.Fatalf("filtro inesperado: %+v", lista)
	}

	reqDel, _ := http.NewRequest(http.MethodDelete, srv.URL+"/itens/2", nil)
	respDel, erro := http.DefaultClient.Do(reqDel)
	if erro != nil {
		t.Fatalf("DELETE: %v", erro)
	}
	if respDel.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /itens/2 = %d, esperado 204", respDel.StatusCode)
	}
	respDel.Body.Close()

	respGet, _ := http.Get(srv.URL + "/itens/2")
	if respGet.StatusCode != http.StatusNotFound {
		t.Fatalf("GET após DELETE = %d, esperado 404", respGet.StatusCode)
	}
	respGet.Body.Close()
}
