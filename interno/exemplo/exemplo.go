// Package exemplo monta um painel com perguntas inventadas.
package exemplo

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/flavio-cesar/aval/interno/banco"
	"github.com/flavio-cesar/aval/interno/contas"
	"github.com/flavio-cesar/aval/interno/decisoes"
)

// Acesso do exemplo. É público de propósito.
const (
	Email = "rafa@exemplo.com.br"
	Senha = "painel-de-exemplo"
)

//go:embed dados.json imagens/*
var arquivos embed.FS

// Limpar apaga só os arquivos que o exemplo cria.
func Limpar(pasta string) error {
	for _, n := range []string{"decisoes.db", "decisoes.db-wal", "decisoes.db-shm", "chave.txt"} {
		if err := os.Remove(filepath.Join(pasta, n)); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("o exemplo já está ligado em outra janela? %w", err)
		}
	}
	return nil
}

type passo struct {
	Agente    string           `json:"agente"`
	HaMin     int              `json:"ha_min"`
	Pergunta  *decisoes.Pedido `json:"pergunta"`
	Imagens   []string         `json:"imagens"`
	Responder *struct {
		Tipo, Texto string
		Escolhidas  []string
		Confirmou   bool
		Leu         bool
	} `json:"responder"`
	DepoisMuda json.RawMessage     `json:"depois_muda"`
	Andamento  *decisoes.Andamento `json:"andamento"`
	AdiarH     int                 `json:"adiar_h"`
}

// Semear passa pelo mesmo caminho dos agentes e da tela, com o relógio no passado.
func Semear(ctx context.Context, b *banco.Banco, c *contas.Contas) error {
	if _, err := c.Comecar(ctx, "Rafa", Email, Senha); err != nil {
		return err
	}
	txt, err := arquivos.ReadFile("dados.json")
	if err != nil {
		return err
	}
	var passos []passo
	if err := json.Unmarshal(txt, &passos); err != nil {
		return err
	}
	d := decisoes.Novo(b)
	agentes := map[string]contas.Agente{}
	for i, p := range passos {
		ha := time.Duration(p.HaMin) * time.Minute
		d.Agora = func() time.Time { return time.Now().Add(-ha) }
		a, ok := agentes[p.Agente]
		if !ok {
			if a, _, err = c.CriarAgente(ctx, p.Agente, map[string]string{"Claude Code": "claude", "Codex": "codex"}[p.Agente]); err != nil {
				return err
			}
			agentes[p.Agente] = a
		}
		if p.Andamento != nil {
			if err := d.Andar(ctx, a, *p.Andamento); err != nil {
				return fmt.Errorf("passo %d: %w", i, err)
			}
		}
		if p.Pergunta == nil {
			continue
		}
		for _, nome := range p.Imagens {
			img, err := arquivos.ReadFile("imagens/" + nome)
			if err != nil {
				return err
			}
			id, err := d.GuardarImagem(ctx, a, "image/jpeg", 1080, 1350, img)
			if err != nil {
				return err
			}
			p.Pergunta.Imagens = append(p.Pergunta.Imagens, id)
		}
		r, err := d.Perguntar(ctx, a, *p.Pergunta)
		if err != nil {
			return fmt.Errorf("passo %d: %w", i, err)
		}
		if p.Responder != nil {
			if _, err := d.Responder(ctx, r.ID, decisoes.NovaResposta{Versao: r.Versao, Tipo: p.Responder.Tipo, Texto: p.Responder.Texto, Escolhidas: p.Responder.Escolhidas, Confirmou: p.Responder.Confirmou, Chave: fmt.Sprintf("exemplo-%020d", i)}); err != nil {
				return fmt.Errorf("passo %d: %w", i, err)
			}
			if p.Responder.Leu {
				d.Agora = func() time.Time { return time.Now().Add(-ha + time.Minute) }
				es, err := d.Buscar(ctx, a, decisoes.Filtro{IDs: []string{r.ID}, Conversa: p.Pergunta.Conversa})
				if err != nil {
					return err
				}
				for _, e := range es {
					if _, err := d.Confirmar(ctx, a, []string{e.Resposta}); err != nil {
						return err
					}
				}
			}
		}
		if len(p.DepoisMuda) > 0 {
			if _, err := d.Atualizar(ctx, a, r.ID, p.DepoisMuda); err != nil {
				return fmt.Errorf("passo %d: %w", i, err)
			}
		}
		if p.AdiarH > 0 {
			d.Agora = time.Now
			if err := d.Adiar(ctx, r.ID, r.Versao, time.Now().Add(time.Duration(p.AdiarH)*time.Hour).UnixMilli()); err != nil {
				return err
			}
		}
	}
	return nil
}
