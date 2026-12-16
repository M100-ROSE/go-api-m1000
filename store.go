package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	ErrNaoEncontrado       = errors.New("item não encontrado")
	ErrInvalido            = errors.New("dados inválidos")
	ErrEstoqueInsuficiente = errors.New("estoque insuficiente para a saída solicitada")
)

type Item struct {
	ID              int64  `json:"id"`
	Nome            string `json:"nome"`
	Categoria       string `json:"categoria"`
	PrecoCentavos   int64  `json:"precoCentavos"`
	Estoque         int    `json:"estoque"`
	CriadoEm        string `json:"criadoEm"`
}

type ItemEntrada struct {
	Nome            string `json:"nome"`
	Categoria       string `json:"categoria"`
	PrecoCentavos   int64  `json:"precoCentavos"`
	Estoque         int    `json:"estoque"`
}

// Tipos de movimentação aceitos pela API.
const (
	TipoEntrada = "entrada"
	TipoSaida   = "saida"
)

// Movimentacao é um registro imutável de entrada ou saída de estoque.
type Movimentacao struct {
	ID         int64  `json:"id"`
	ItemID     int64  `json:"itemId"`
	Tipo       string `json:"tipo"`
	Quantidade int    `json:"quantidade"`
	Motivo     string `json:"motivo"`
	CriadoEm   string `json:"criadoEm"`
}

// MovimentacaoEntrada é o corpo aceito em POST /itens/{id}/movimentacoes.
type MovimentacaoEntrada struct {
	Tipo       string `json:"tipo"`
	Quantidade int    `json:"quantidade"`
	Motivo     string `json:"motivo"`
}

// estadoDados é o formato atual do arquivo de persistência.
// O formato antigo (array JSON de itens) continua sendo aceito na leitura.
type estadoDados struct {
	Itens         []Item         `json:"itens"`
	Movimentacoes []Movimentacao `json:"movimentacoes"`
}

type Loja struct {
	mu            sync.Mutex
	caminho       string
	itens         []Item
	movimentacoes []Movimentacao
}

func NovaLoja(caminho string) (*Loja, error) {
	loja := &Loja{caminho: caminho, itens: []Item{}, movimentacoes: []Movimentacao{}}
	if caminho != "" {
		if _, erro := os.Stat(caminho); erro == nil {
			conteudo, erro := os.ReadFile(caminho)
			if erro != nil {
				return nil, erro
			}
			if len(strings.TrimSpace(string(conteudo))) > 0 {
				// Compatibilidade: o formato antigo gravava um array de itens;
				// o formato atual grava o objeto estadoDados.
				if strings.HasPrefix(strings.TrimSpace(string(conteudo)), "[") {
					if erro := json.Unmarshal(conteudo, &loja.itens); erro != nil {
						return nil, erro
					}
				} else {
					var estado estadoDados
					if erro := json.Unmarshal(conteudo, &estado); erro != nil {
						return nil, erro
					}
					loja.itens = estado.Itens
					loja.movimentacoes = estado.Movimentacoes
				}
			}
		}
	}
	if loja.itens == nil {
		loja.itens = []Item{}
	}
	if loja.movimentacoes == nil {
		loja.movimentacoes = []Movimentacao{}
	}
	return loja, nil
}

func (l *Loja) salvarLocked() error {
	if l.caminho == "" {
		return nil
	}
	if erro := os.MkdirAll(filepath.Dir(l.caminho), 0o755); erro != nil {
		return erro
	}
	estado := estadoDados{Itens: l.itens, Movimentacoes: l.movimentacoes}
	conteudo, erro := json.MarshalIndent(estado, "", "  ")
	if erro != nil {
		return erro
	}
	return os.WriteFile(l.caminho, conteudo, 0o644)
}

func validarEntrada(e ItemEntrada) error {
	if strings.TrimSpace(e.Nome) == "" {
		return errors.New("o nome é obrigatório")
	}
	if e.PrecoCentavos <= 0 {
		return errors.New("precoCentavos deve ser maior que zero")
	}
	if e.Estoque < 0 {
		return errors.New("estoque não pode ser negativo")
	}
	return nil
}

func (l *Loja) Listar(categoria, busca string) []Item {
	l.mu.Lock()
	defer l.mu.Unlock()
	resultado := []Item{}
	busca = strings.ToLower(strings.TrimSpace(busca))
	for _, item := range l.itens {
		if categoria != "" && item.Categoria != categoria {
			continue
		}
		if busca != "" && !strings.Contains(strings.ToLower(item.Nome), busca) {
			continue
		}
		resultado = append(resultado, item)
	}
	sort.Slice(resultado, func(i, j int) bool { return resultado[i].ID < resultado[j].ID })
	return resultado
}

func (l *Loja) Buscar(id int64) (Item, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, item := range l.itens {
		if item.ID == id {
			return item, true
		}
	}
	return Item{}, false
}

func (l *Loja) Criar(entrada ItemEntrada) (Item, error) {
	if erro := validarEntrada(entrada); erro != nil {
		return Item{}, erro
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	var maior int64
	for _, item := range l.itens {
		if item.ID > maior {
			maior = item.ID
		}
	}
	categoria := strings.TrimSpace(entrada.Categoria)
	if categoria == "" {
		categoria = "geral"
	}
	item := Item{
		ID:            maior + 1,
		Nome:          strings.TrimSpace(entrada.Nome),
		Categoria:     categoria,
		PrecoCentavos: entrada.PrecoCentavos,
		Estoque:       entrada.Estoque,
		CriadoEm:      time.Now().UTC().Format(time.RFC3339),
	}
	l.itens = append(l.itens, item)
	if erro := l.salvarLocked(); erro != nil {
		return Item{}, erro
	}
	return item, nil
}

func (l *Loja) Atualizar(id int64, entrada ItemEntrada) (Item, error) {
	if erro := validarEntrada(entrada); erro != nil {
		return Item{}, erro
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for i, item := range l.itens {
		if item.ID == id {
			categoria := strings.TrimSpace(entrada.Categoria)
			if categoria == "" {
				categoria = item.Categoria
			}
			atualizado := Item{
				ID:            id,
				Nome:          strings.TrimSpace(entrada.Nome),
				Categoria:     categoria,
				PrecoCentavos: entrada.PrecoCentavos,
				Estoque:       entrada.Estoque,
				CriadoEm:      item.CriadoEm,
			}
			l.itens[i] = atualizado
			if erro := l.salvarLocked(); erro != nil {
				return Item{}, erro
			}
			return atualizado, nil
		}
	}
	return Item{}, ErrNaoEncontrado
}

func (l *Loja) Remover(id int64) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i, item := range l.itens {
		if item.ID == id {
			l.itens = append(l.itens[:i], l.itens[i+1:]...)
			_ = l.salvarLocked()
			return true
		}
	}
	return false
}

// tipoNormalizado aceita "entrada"/"saida" ignorando espaços e maiúsculas.
func tipoNormalizado(tipo string) string {
	return strings.ToLower(strings.TrimSpace(tipo))
}

func validarMovimentacao(e MovimentacaoEntrada) error {
	tipo := tipoNormalizado(e.Tipo)
	if tipo != TipoEntrada && tipo != TipoSaida {
		return errors.New("tipo deve ser 'entrada' ou 'saida'")
	}
	if e.Quantidade <= 0 {
		return errors.New("quantidade deve ser maior que zero")
	}
	return nil
}

// RegistrarMovimentacao aplica uma entrada ou saída ao estoque do item e
// grava o registro da movimentação na mesma operação (sob o mutex da loja).
// Na saída, se a quantidade passar do estoque, nada é alterado e o erro é
// ErrEstoqueInsuficiente. Se a persistência falhar, estoque e histórico são
// revertidos em memória.
func (l *Loja) RegistrarMovimentacao(itemID int64, entrada MovimentacaoEntrada) (Movimentacao, error) {
	if erro := validarMovimentacao(entrada); erro != nil {
		return Movimentacao{}, erro
	}
	tipo := tipoNormalizado(entrada.Tipo)
	l.mu.Lock()
	defer l.mu.Unlock()
	indice := -1
	for i, item := range l.itens {
		if item.ID == itemID {
			indice = i
			break
		}
	}
	if indice < 0 {
		return Movimentacao{}, ErrNaoEncontrado
	}
	if tipo == TipoSaida && entrada.Quantidade > l.itens[indice].Estoque {
		return Movimentacao{}, ErrEstoqueInsuficiente
	}
	var maior int64
	for _, mov := range l.movimentacoes {
		if mov.ID > maior {
			maior = mov.ID
		}
	}
	movimentacao := Movimentacao{
		ID:         maior + 1,
		ItemID:     itemID,
		Tipo:       tipo,
		Quantidade: entrada.Quantidade,
		Motivo:     strings.TrimSpace(entrada.Motivo),
		CriadoEm:   time.Now().UTC().Format(time.RFC3339),
	}
	estoqueAnterior := l.itens[indice].Estoque
	if tipo == TipoEntrada {
		l.itens[indice].Estoque += entrada.Quantidade
	} else {
		l.itens[indice].Estoque -= entrada.Quantidade
	}
	l.movimentacoes = append(l.movimentacoes, movimentacao)
	if erro := l.salvarLocked(); erro != nil {
		l.itens[indice].Estoque = estoqueAnterior
		l.movimentacoes = l.movimentacoes[:len(l.movimentacoes)-1]
		return Movimentacao{}, erro
	}
	return movimentacao, nil
}

// ListarMovimentacoes devolve o histórico de um item, do mais recente para o
// mais antigo. Retorna ErrNaoEncontrado se o item não existir.
func (l *Loja) ListarMovimentacoes(itemID int64) ([]Movimentacao, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	encontrado := false
	for _, item := range l.itens {
		if item.ID == itemID {
			encontrado = true
			break
		}
	}
	if !encontrado {
		return nil, ErrNaoEncontrado
	}
	resultado := []Movimentacao{}
	for _, mov := range l.movimentacoes {
		if mov.ItemID == itemID {
			resultado = append(resultado, mov)
		}
	}
	sort.Slice(resultado, func(i, j int) bool { return resultado[i].ID > resultado[j].ID })
	return resultado, nil
}

// ListarMovimentacoesGlobais devolve movimentações de todos os itens,
// do mais recente para o mais antigo. tipo vazio lista todos os tipos e
// itemID zero lista todos os itens; um itemID inexistente apenas filtra
// (lista vazia), sem erro.
func (l *Loja) ListarMovimentacoesGlobais(tipo string, itemID int64) ([]Movimentacao, error) {
	tipo = tipoNormalizado(tipo)
	if tipo != "" && tipo != TipoEntrada && tipo != TipoSaida {
		return nil, errors.New("tipo deve ser 'entrada' ou 'saida'")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	resultado := []Movimentacao{}
	for _, mov := range l.movimentacoes {
		if tipo != "" && mov.Tipo != tipo {
			continue
		}
		if itemID != 0 && mov.ItemID != itemID {
			continue
		}
		resultado = append(resultado, mov)
	}
	sort.Slice(resultado, func(i, j int) bool { return resultado[i].ID > resultado[j].ID })
	return resultado, nil
}

type ResumoCategoria struct {
	Categoria   string `json:"categoria"`
	Itens       int    `json:"itens"`
	ValorCentavos int64  `json:"valorCentavos"`
}

type Resumo struct {
	TotalItens           int               `json:"totalItens"`
	ValorEstoqueCentavos int64             `json:"valorEstoqueCentavos"`
	PorCategoria         []ResumoCategoria `json:"porCategoria"`
	// Totais (em unidades) de entradas e saídas no mês corrente (UTC).
	EntradasMesCorrente int `json:"entradasMesCorrente"`
	SaidasMesCorrente   int `json:"saidasMesCorrente"`
}

func (l *Loja) Resumir() Resumo {
	l.mu.Lock()
	defer l.mu.Unlock()
	mapa := map[string]*ResumoCategoria{}
	var totalValor int64
	for _, item := range l.itens {
		valor := item.PrecoCentavos * int64(item.Estoque)
		totalValor += valor
		cat, ok := mapa[item.Categoria]
		if !ok {
			cat = &ResumoCategoria{Categoria: item.Categoria}
			mapa[item.Categoria] = cat
		}
		cat.Itens++
		cat.ValorCentavos += valor
	}
	categorias := []ResumoCategoria{}
	for _, cat := range mapa {
		categorias = append(categorias, *cat)
	}
	sort.Slice(categorias, func(i, j int) bool {
		if categorias[i].ValorCentavos != categorias[j].ValorCentavos {
			return categorias[i].ValorCentavos > categorias[j].ValorCentavos
		}
		return categorias[i].Categoria < categorias[j].Categoria
	})
	mesAtual := mesCorrente()
	var entradas, saidas int
	for _, mov := range l.movimentacoes {
		if !strings.HasPrefix(mov.CriadoEm, mesAtual+"-") {
			continue
		}
		if mov.Tipo == TipoEntrada {
			entradas += mov.Quantidade
		} else if mov.Tipo == TipoSaida {
			saidas += mov.Quantidade
		}
	}
	return Resumo{
		TotalItens:           len(l.itens),
		ValorEstoqueCentavos: totalValor,
		PorCategoria:         categorias,
		EntradasMesCorrente:  entradas,
		SaidasMesCorrente:    saidas,
	}
}

// ResumoMovimentacoes agrega as movimentações de um mês (UTC).
// Entradas e Saidas são somas das quantidades movimentadas em unidades.
type ResumoMovimentacoes struct {
	Mes                string `json:"mes"`
	Entradas           int    `json:"entradas"`
	Saidas             int    `json:"saidas"`
	Liquido            int    `json:"liquido"`
	TotalMovimentacoes int    `json:"totalMovimentacoes"`
}

func mesCorrente() string {
	return time.Now().UTC().Format("2006-01")
}

func validarMes(mes string) error {
	if len(mes) != 7 {
		return fmt.Errorf("%w: mês deve estar no formato AAAA-MM", ErrInvalido)
	}
	instante, erro := time.Parse("2006-01", mes)
	if erro != nil || instante.Format("2006-01") != mes {
		return fmt.Errorf("%w: mês deve estar no formato AAAA-MM", ErrInvalido)
	}
	return nil
}

// ResumirMovimentacoes soma entradas e saídas do mês indicado no formato
// AAAA-MM (UTC). Mês vazio equivale ao mês corrente.
func (l *Loja) ResumirMovimentacoes(mes string) (ResumoMovimentacoes, error) {
	mes = strings.TrimSpace(mes)
	if mes == "" {
		mes = mesCorrente()
	}
	if erro := validarMes(mes); erro != nil {
		return ResumoMovimentacoes{}, erro
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	resumo := ResumoMovimentacoes{Mes: mes}
	for _, mov := range l.movimentacoes {
		if !strings.HasPrefix(mov.CriadoEm, mes+"-") {
			continue
		}
		resumo.TotalMovimentacoes++
		if mov.Tipo == TipoEntrada {
			resumo.Entradas += mov.Quantidade
		} else if mov.Tipo == TipoSaida {
			resumo.Saidas += mov.Quantidade
		}
	}
	resumo.Liquido = resumo.Entradas - resumo.Saidas
	return resumo, nil
}
