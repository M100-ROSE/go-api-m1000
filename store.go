package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	ErrNaoEncontrado = errors.New("item não encontrado")
	ErrInvalido      = errors.New("dados inválidos")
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

type Loja struct {
	mu     sync.Mutex
	caminho string
	itens  []Item
}

func NovaLoja(caminho string) (*Loja, error) {
	loja := &Loja{caminho: caminho, itens: []Item{}}
	if caminho != "" {
		if _, erro := os.Stat(caminho); erro == nil {
			conteudo, erro := os.ReadFile(caminho)
			if erro != nil {
				return nil, erro
			}
			if len(conteudo) > 0 {
				if erro := json.Unmarshal(conteudo, &loja.itens); erro != nil {
					return nil, erro
				}
			}
		}
	}
	if loja.itens == nil {
		loja.itens = []Item{}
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
	conteudo, erro := json.MarshalIndent(l.itens, "", "  ")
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

type ResumoCategoria struct {
	Categoria   string `json:"categoria"`
	Itens       int    `json:"itens"`
	ValorCentavos int64  `json:"valorCentavos"`
}

type Resumo struct {
	TotalItens            int               `json:"totalItens"`
	ValorEstoqueCentavos  int64             `json:"valorEstoqueCentavos"`
	PorCategoria          []ResumoCategoria `json:"porCategoria"`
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
	return Resumo{
		TotalItens:           len(l.itens),
		ValorEstoqueCentavos: totalValor,
		PorCategoria:         categorias,
	}
}
