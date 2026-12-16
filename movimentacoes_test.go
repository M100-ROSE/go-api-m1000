package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func criarItem(t *testing.T, url string, estoque int) int64 {
	t.Helper()
	corpo := fmt.Sprintf(`{"nome":"Item","categoria":"geral","precoCentavos":1000,"estoque":%d}`, estoque)
	resp, criado := postar(t, url, corpo)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /itens = %d, esperado 201", resp.StatusCode)
	}
	idFloat, ok := criado["id"].(float64)
	if !ok {
		t.Fatalf("id inesperado ao criar item: %v", criado["id"])
	}
	return int64(idFloat)
}

func postarMovimentacao(t *testing.T, url string, caminho string, corpo string) (*http.Response, map[string]any) {
	t.Helper()
	req, erro := http.NewRequest(http.MethodPost, url+caminho, bytes.NewBufferString(corpo))
	if erro != nil {
		t.Fatalf("montar POST %s: %v", caminho, erro)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, erro := http.DefaultClient.Do(req)
	if erro != nil {
		t.Fatalf("POST %s: %v", caminho, erro)
	}
	defer resp.Body.Close()
	var dados map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&dados)
	return resp, dados
}

func registrarOK(t *testing.T, url string, caminho string, corpo string) {
	t.Helper()
	resp, _ := postarMovimentacao(t, url, caminho, corpo)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST %s = %d, esperado 201", caminho, resp.StatusCode)
	}
}

func buscarItemPorURL(t *testing.T, url string, id int64) Item {
	t.Helper()
	resp, erro := http.Get(fmt.Sprintf("%s/itens/%d", url, id))
	if erro != nil {
		t.Fatalf("GET /itens/%d: %v", id, erro)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /itens/%d = %d, esperado 200", id, resp.StatusCode)
	}
	var item Item
	_ = json.NewDecoder(resp.Body).Decode(&item)
	return item
}

func listarMovimentacoesURL(t *testing.T, url string, caminho string) ([]Movimentacao, int) {
	t.Helper()
	resp, erro := http.Get(url + caminho)
	if erro != nil {
		t.Fatalf("GET %s: %v", caminho, erro)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s = %d, esperado 200", caminho, resp.StatusCode)
	}
	var lista struct {
		Movimentacoes []Movimentacao `json:"movimentacoes"`
		Total         int            `json:"total"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&lista)
	return lista.Movimentacoes, lista.Total
}

func TestMovimentacaoEntradaSaidaEListagens(t *testing.T) {
	srv := novoServidor(t)
	defer srv.Close()

	id := criarItem(t, srv.URL, 10)
	if id != 1 {
		t.Fatalf("id do item = %d, esperado 1", id)
	}

	resp, dados := postarMovimentacao(t, srv.URL, "/itens/1/movimentacoes", `{"tipo":"entrada","quantidade":5,"motivo":"compra"}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST entrada = %d, esperado 201", resp.StatusCode)
	}
	if dados["tipo"] != "entrada" || dados["quantidade"] != float64(5) || dados["itemId"] != float64(1) || dados["id"] != float64(1) || dados["motivo"] != "compra" {
		t.Fatalf("movimentação de entrada inesperada: %v", dados)
	}
	if criadoEm, ok := dados["criadoEm"].(string); !ok || criadoEm == "" {
		t.Fatalf("criadoEm inesperado: %v", dados["criadoEm"])
	}
	if item := buscarItemPorURL(t, srv.URL, 1); item.Estoque != 15 {
		t.Fatalf("estoque após entrada = %d, esperado 15", item.Estoque)
	}

	resp, _ = postarMovimentacao(t, srv.URL, "/itens/1/movimentacoes", `{"tipo":"saida","quantidade":4}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST saída = %d, esperado 201", resp.StatusCode)
	}
	if item := buscarItemPorURL(t, srv.URL, 1); item.Estoque != 11 {
		t.Fatalf("estoque após saída = %d, esperado 11", item.Estoque)
	}

	// Histórico do item: mais recente primeiro.
	movimentacoes, total := listarMovimentacoesURL(t, srv.URL, "/itens/1/movimentacoes")
	if total != 2 || len(movimentacoes) != 2 {
		t.Fatalf("histórico inesperado: total=%d len=%d", total, len(movimentacoes))
	}
	if movimentacoes[0].ID != 2 || movimentacoes[0].Tipo != "saida" || movimentacoes[0].Quantidade != 4 {
		t.Fatalf("primeira movimentação deveria ser a saída: %+v", movimentacoes[0])
	}
	if movimentacoes[1].ID != 1 || movimentacoes[1].Tipo != "entrada" || movimentacoes[1].Quantidade != 5 {
		t.Fatalf("segunda movimentação deveria ser a entrada: %+v", movimentacoes[1])
	}

	// /resumo inclui os totais do mês corrente.
	respResumo, _ := http.Get(srv.URL + "/resumo")
	if respResumo.StatusCode != http.StatusOK {
		t.Fatalf("GET /resumo = %d, esperado 200", respResumo.StatusCode)
	}
	var resumo Resumo
	_ = json.NewDecoder(respResumo.Body).Decode(&resumo)
	respResumo.Body.Close()
	if resumo.EntradasMesCorrente != 5 || resumo.SaidasMesCorrente != 4 {
		t.Fatalf("totais do mês no /resumo inesperados: %+v", resumo)
	}

	// /resumo/movimentacoes sem mês usa o mês corrente.
	mesAtual := time.Now().UTC().Format("2006-01")
	respMes, _ := http.Get(srv.URL + "/resumo/movimentacoes")
	if respMes.StatusCode != http.StatusOK {
		t.Fatalf("GET /resumo/movimentacoes = %d, esperado 200", respMes.StatusCode)
	}
	var resumoMov ResumoMovimentacoes
	_ = json.NewDecoder(respMes.Body).Decode(&resumoMov)
	respMes.Body.Close()
	if resumoMov.Mes != mesAtual || resumoMov.Entradas != 5 || resumoMov.Saidas != 4 || resumoMov.Liquido != 1 || resumoMov.TotalMovimentacoes != 2 {
		t.Fatalf("resumo de movimentações inesperado: %+v", resumoMov)
	}

	// Mês sem movimentações zera os totais.
	respVazio, _ := http.Get(srv.URL + "/resumo/movimentacoes?mes=2000-01")
	var resumoVazio ResumoMovimentacoes
	_ = json.NewDecoder(respVazio.Body).Decode(&resumoVazio)
	respVazio.Body.Close()
	if resumoVazio.Mes != "2000-01" || resumoVazio.Entradas != 0 || resumoVazio.Saidas != 0 || resumoVazio.TotalMovimentacoes != 0 {
		t.Fatalf("resumo de mês vazio inesperado: %+v", resumoVazio)
	}

	// Formato de mês inválido é 400.
	for _, caminho := range []string{"/resumo/movimentacoes?mes=abc", "/resumo/movimentacoes?mes=2026-13", "/resumo/movimentacoes?mes=2026-1"} {
		respInvalido, _ := http.Get(srv.URL + caminho)
		if respInvalido.StatusCode != http.StatusBadRequest {
			t.Fatalf("GET %s = %d, esperado 400", caminho, respInvalido.StatusCode)
		}
		respInvalido.Body.Close()
	}
}

func TestMovimentacaoSaidaSemEstoqueNaoAlteraNada(t *testing.T) {
	srv := novoServidor(t)
	defer srv.Close()

	criarItem(t, srv.URL, 3)

	resp, dados := postarMovimentacao(t, srv.URL, "/itens/1/movimentacoes", `{"tipo":"saida","quantidade":4}`)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("saída maior que o estoque = %d, esperado 422", resp.StatusCode)
	}
	mensagem, ok := dados["erro"].(string)
	if !ok || !strings.Contains(mensagem, "estoque insuficiente") {
		t.Fatalf("erro inesperado para saída sem estoque: %v", dados["erro"])
	}

	if item := buscarItemPorURL(t, srv.URL, 1); item.Estoque != 3 {
		t.Fatalf("estoque deveria continuar 3, veio %d", item.Estoque)
	}
	if _, total := listarMovimentacoesURL(t, srv.URL, "/itens/1/movimentacoes"); total != 0 {
		t.Fatalf("nenhuma movimentação deveria ter sido registrada, total=%d", total)
	}
	if _, total := listarMovimentacoesURL(t, srv.URL, "/movimentacoes"); total != 0 {
		t.Fatalf("listagem global deveria estar vazia, total=%d", total)
	}
}

func TestMovimentacaoValidacoesE404(t *testing.T) {
	srv := novoServidor(t)
	defer srv.Close()

	criarItem(t, srv.URL, 5)

	casos := []struct {
		nome     string
		caminho  string
		corpo    string
		esperado int
	}{
		{"tipo inválido", "/itens/1/movimentacoes", `{"tipo":"transferencia","quantidade":1}`, http.StatusBadRequest},
		{"tipo ausente", "/itens/1/movimentacoes", `{"quantidade":1}`, http.StatusBadRequest},
		{"quantidade zero", "/itens/1/movimentacoes", `{"tipo":"entrada","quantidade":0}`, http.StatusBadRequest},
		{"quantidade negativa", "/itens/1/movimentacoes", `{"tipo":"saida","quantidade":-2}`, http.StatusBadRequest},
		{"json inválido", "/itens/1/movimentacoes", `{`, http.StatusBadRequest},
		{"item inexistente ao registrar", "/itens/999/movimentacoes", `{"tipo":"entrada","quantidade":1}`, http.StatusNotFound},
	}
	for _, caso := range casos {
		resp, _ := postarMovimentacao(t, srv.URL, caso.caminho, caso.corpo)
		if resp.StatusCode != caso.esperado {
			t.Fatalf("%s: POST %s = %d, esperado %d", caso.nome, caso.caminho, resp.StatusCode, caso.esperado)
		}
	}

	respGet, _ := http.Get(srv.URL + "/itens/999/movimentacoes")
	if respGet.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /itens/999/movimentacoes = %d, esperado 404", respGet.StatusCode)
	}
	respGet.Body.Close()

	if item := buscarItemPorURL(t, srv.URL, 1); item.Estoque != 5 {
		t.Fatalf("estoque deveria continuar 5 após validações, veio %d", item.Estoque)
	}
	if _, total := listarMovimentacoesURL(t, srv.URL, "/itens/1/movimentacoes"); total != 0 {
		t.Fatalf("validações não deveriam registrar movimentações, total=%d", total)
	}
}

func TestMovimentacaoGlobalEFiltros(t *testing.T) {
	srv := novoServidor(t)
	defer srv.Close()

	criarItem(t, srv.URL, 10)
	criarItem(t, srv.URL, 10)

	registrarOK(t, srv.URL, "/itens/1/movimentacoes", `{"tipo":"entrada","quantidade":5}`)
	registrarOK(t, srv.URL, "/itens/1/movimentacoes", `{"tipo":"saida","quantidade":2}`)
	registrarOK(t, srv.URL, "/itens/2/movimentacoes", `{"tipo":"entrada","quantidade":7,"motivo":"nota fiscal"}`)
	registrarOK(t, srv.URL, "/itens/2/movimentacoes", `{"tipo":"saida","quantidade":1}`)

	// Global: todas, da mais recente para a mais antiga.
	movimentacoes, total := listarMovimentacoesURL(t, srv.URL, "/movimentacoes")
	if total != 4 || len(movimentacoes) != 4 {
		t.Fatalf("listagem global inesperada: total=%d len=%d", total, len(movimentacoes))
	}
	if movimentacoes[0].ID != 4 || movimentacoes[3].ID != 1 {
		t.Fatalf("ordenação global deveria ser decrescente por id: %+v", movimentacoes)
	}

	// Filtro por tipo.
	entradas, totalEntradas := listarMovimentacoesURL(t, srv.URL, "/movimentacoes?tipo=entrada")
	if totalEntradas != 2 || len(entradas) != 2 {
		t.Fatalf("filtro tipo=entrada inesperado: total=%d", totalEntradas)
	}
	for _, mov := range entradas {
		if mov.Tipo != "entrada" {
			t.Fatalf("filtro tipo=entrada trouxe %q", mov.Tipo)
		}
	}

	// Filtros combinados por tipo e item.
	combinadas, totalCombinadas := listarMovimentacoesURL(t, srv.URL, "/movimentacoes?tipo=saida&itemId=2")
	if totalCombinadas != 1 || len(combinadas) != 1 || combinadas[0].ItemID != 2 || combinadas[0].Quantidade != 1 {
		t.Fatalf("filtro combinado inesperado: %+v total=%d", combinadas, totalCombinadas)
	}

	// itemId inexistente apenas filtra (lista vazia), sem erro.
	if _, totalFiltrado := listarMovimentacoesURL(t, srv.URL, "/movimentacoes?itemId=999"); totalFiltrado != 0 {
		t.Fatalf("itemId=999 deveria filtrar para zero, total=%d", totalFiltrado)
	}

	// Parâmetros inválidos são 400.
	for _, caminho := range []string{"/movimentacoes?tipo=invalido", "/movimentacoes?itemId=abc", "/movimentacoes?itemId=0"} {
		respInvalido, _ := http.Get(srv.URL + caminho)
		if respInvalido.StatusCode != http.StatusBadRequest {
			t.Fatalf("GET %s = %d, esperado 400", caminho, respInvalido.StatusCode)
		}
		respInvalido.Body.Close()
	}
}

func TestPersistenciaLegadoEMovimentacoes(t *testing.T) {
	caminho := filepath.Join(t.TempDir(), "dados.json")
	legado := `[{"id":7,"nome":"Teclado","categoria":"perifericos","precoCentavos":34990,"estoque":3,"criadoEm":"2026-01-01T00:00:00Z"}]`
	if erro := os.WriteFile(caminho, []byte(legado), 0o644); erro != nil {
		t.Fatalf("escrever arquivo legado: %v", erro)
	}

	loja, erro := NovaLoja(caminho)
	if erro != nil {
		t.Fatalf("NovaLoja com arquivo legado: %v", erro)
	}
	item, encontrado := loja.Buscar(7)
	if !encontrado || item.Estoque != 3 {
		t.Fatalf("item legado não carregou como esperado: %+v encontrado=%v", item, encontrado)
	}

	mov, erro := loja.RegistrarMovimentacao(7, MovimentacaoEntrada{Tipo: "entrada", Quantidade: 4, Motivo: "reposicao"})
	if erro != nil {
		t.Fatalf("RegistrarMovimentacao na loja legada: %v", erro)
	}
	if mov.ID != 1 || mov.ItemID != 7 || mov.Tipo != "entrada" || mov.Quantidade != 4 {
		t.Fatalf("movimentação inesperada: %+v", mov)
	}

	_, erro = loja.RegistrarMovimentacao(7, MovimentacaoEntrada{Tipo: TipoSaida, Quantidade: 99})
	if erro != ErrEstoqueInsuficiente {
		t.Fatalf("saída sem estoque na loja = %v, esperado ErrEstoqueInsuficiente", erro)
	}

	// Reabre o arquivo (agora no formato objeto) e confere estoque e histórico.
	loja2, erro := NovaLoja(caminho)
	if erro != nil {
		t.Fatalf("NovaLoja após salvar movimentações: %v", erro)
	}
	item2, encontrado := loja2.Buscar(7)
	if !encontrado || item2.Estoque != 7 {
		t.Fatalf("estoque persistido inesperado: %+v encontrado=%v", item2, encontrado)
	}
	movimentacoes, erro := loja2.ListarMovimentacoes(7)
	if erro != nil {
		t.Fatalf("ListarMovimentacoes após reabrir: %v", erro)
	}
	if len(movimentacoes) != 1 || movimentacoes[0].Tipo != "entrada" || movimentacoes[0].Quantidade != 4 {
		t.Fatalf("histórico persistido inesperado: %+v", movimentacoes)
	}
}
