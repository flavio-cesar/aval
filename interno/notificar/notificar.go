package notificar

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/flavio-cesar/aval/interno/banco"
	"github.com/flavio-cesar/aval/interno/contas"
	"github.com/flavio-cesar/aval/interno/decisoes"
)

// Motor junta as chegadas e avisa os aparelhos do dono.
type Motor struct {
	b      *banco.Banco
	d      *decisoes.Servico
	envia  Enviador
	log    *slog.Logger
	acorda chan struct{}
	mu     sync.Mutex
	novas  []decisoes.Chegada
	// Junta é quanto espera para um lote de perguntas virar um aviso só.
	Junta time.Duration
	// NoAplicativo manda o mesmo aviso aos celulares ligados por código.
	NoAplicativo func(aviso any)
}

// Novo prepara o motor. Sem enviador, usa o serviço de push de verdade.
func Novo(b *banco.Banco, d *decisoes.Servico, e Enviador, log *slog.Logger) *Motor {
	m := &Motor{b: b, d: d, envia: e, log: log, acorda: make(chan struct{}, 1), Junta: 8 * time.Second, NoAplicativo: func(any) {}}
	if e == nil {
		m.envia = &tardio{b: b}
	}
	d.Chegou = m.chegou
	return m
}

func (m *Motor) chegou(c decisoes.Chegada) {
	m.mu.Lock()
	m.novas = append(m.novas, c)
	m.mu.Unlock()
	m.Acordar()
}

// Acordar pede para a fila andar agora.
func (m *Motor) Acordar() {
	select {
	case m.acorda <- struct{}{}:
	default:
	}
}

const lugarVapid = "conta.vapid"

func chaves(ctx context.Context, b *banco.Banco) (*Vapid, error) {
	var cifrada []byte
	if err := b.Leitura.QueryRowContext(ctx, `SELECT vapid_cifrado FROM conta WHERE id=1`).Scan(&cifrada); err != nil {
		return nil, err
	}
	if len(cifrada) > 0 {
		der, err := b.Cofre.Abrir(lugarVapid, cifrada)
		if err != nil {
			return nil, err
		}
		return LerVapid(der)
	}
	v, der, err := NovaVapid()
	if err != nil {
		return nil, err
	}
	_, err = b.Escrita.ExecContext(ctx, `UPDATE conta SET vapid_cifrado=? WHERE id=1`, b.Cofre.Guardar(lugarVapid, der))
	return v, err
}

// tardio cria as chaves de push só quando o painel já tem dono.
type tardio struct {
	b *banco.Banco
	m sync.Mutex
	w *WebPush
}

func (p *tardio) pronto(ctx context.Context) (*WebPush, error) {
	p.m.Lock()
	defer p.m.Unlock()
	if p.w != nil {
		return p.w, nil
	}
	v, err := chaves(ctx, p.b)
	if err != nil {
		return nil, err
	}
	var email string
	if err := p.b.Leitura.QueryRowContext(ctx, `SELECT email FROM usuarios`).Scan(&email); err != nil {
		return nil, err
	}
	p.w = &WebPush{Vapid: v, Contato: "mailto:" + email, HTTP: &http.Client{Timeout: 15 * time.Second,
		// Um serviço de push não redireciona; seguir abriria caminho para fora da lista permitida.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	return p.w, nil
}

func (p *tardio) Enviar(ctx context.Context, d Destino, mensagem []byte, assunto string) error {
	w, err := p.pronto(ctx)
	if err != nil {
		return err
	}
	return w.Enviar(ctx, d, mensagem, assunto)
}

// Publica é a chave que o navegador precisa para inscrever o aparelho.
func (m *Motor) Publica(ctx context.Context) string {
	if t, ok := m.envia.(*tardio); ok {
		if w, err := t.pronto(ctx); err == nil {
			return w.Vapid.Publica()
		}
	}
	return ""
}

// ---- aparelhos ----

// Aparelho que recebe avisos.
type Aparelho struct {
	ID       int64  `json:"id"`
	Nome     string `json:"nome"`
	CriadoEm int64  `json:"criadoEm"`
	UltimoOK *int64 `json:"ultimoOk"`
}

// servicosDePush são os únicos destinos aceitos. Sem isso, um endereço de
// inscrição inventado faria o servidor bater em qualquer lugar.
var servicosDePush = []string{".googleapis.com", ".push.apple.com", ".push.services.mozilla.com", ".notify.windows.com"}

// PermitirDestino só existe para os testes usarem um serviço de push local.
var PermitirDestino = func(string) bool { return false }

func destinoValido(endereco string) bool {
	if PermitirDestino(endereco) {
		return true
	}
	u, err := url.Parse(endereco)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || len(endereco) > 1000 {
		return false
	}
	for _, s := range servicosDePush {
		if strings.HasSuffix(strings.ToLower(u.Hostname()), s) {
			return true
		}
	}
	return false
}

// Inscrever liga os avisos no aparelho desta sessão.
func (m *Motor) Inscrever(ctx context.Context, sessao []byte, nome, endereco, p256dh, auth string) error {
	p, e1 := b64.DecodeString(strings.TrimRight(p256dh, "="))
	a, e2 := b64.DecodeString(strings.TrimRight(auth, "="))
	if !destinoValido(endereco) || e1 != nil || e2 != nil || len(p) != 65 || len(a) != 16 {
		return contas.Recusa("", "Este navegador mandou uma inscrição que não reconheço.")
	}
	if r := []rune(nome); len(r) > 60 {
		nome = string(r[:60])
	}
	_, err := m.b.Escrita.ExecContext(ctx, `INSERT INTO aparelhos (sessao_hash, nome, endereco, p256dh, auth, criado_em) VALUES (?,?,?,?,?,?)
		ON CONFLICT(endereco) DO UPDATE SET sessao_hash=excluded.sessao_hash, nome=excluded.nome, p256dh=excluded.p256dh, auth=excluded.auth`, sessao, nome, endereco, p, a, time.Now().UnixMilli())
	return err
}

// Desligar tira um aparelho, pelo id ou pelo endereço.
func (m *Motor) Desligar(ctx context.Context, id int64, endereco string) error {
	_, err := m.b.Escrita.ExecContext(ctx, `DELETE FROM aparelhos WHERE id=? OR endereco=?`, id, endereco)
	return err
}

// Aparelhos que recebem avisos.
func (m *Motor) Aparelhos(ctx context.Context) ([]Aparelho, error) {
	linhas, err := m.b.Leitura.QueryContext(ctx, `SELECT id, nome, criado_em, ultimo_ok FROM aparelhos ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	saida := []Aparelho{}
	for linhas.Next() {
		var a Aparelho
		if err := linhas.Scan(&a.ID, &a.Nome, &a.CriadoEm, &a.UltimoOK); err != nil {
			return nil, err
		}
		saida = append(saida, a)
	}
	return saida, linhas.Err()
}

// Teste é o aviso de demonstração.
func Teste() any {
	return carga{Titulo: "É assim que chega", Corpo: "Quando um agente precisar de você, o aviso aparece aqui.", URL: "/", Tag: "teste"}
}

// Recado avisa todos os aparelhos do dono sobre algo do próprio painel.
func (m *Motor) Recado(ctx context.Context, titulo, corpo, tag string) error {
	c := carga{Titulo: titulo, Corpo: corpo, URL: "/ajustes", Tag: tag, Em: time.Now().Unix()}
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	agora := time.Now().UnixMilli()
	if _, err = m.b.Escrita.ExecContext(ctx, `INSERT INTO entregas (aparelho_id, carga, proxima_em, criada_em) SELECT id, ?, ?, ? FROM aparelhos`, string(b), agora, agora); err != nil {
		return err
	}
	m.NoAplicativo(c)
	m.Acordar()
	return nil
}

// Desde junta num aviso só o que chegou depois daquele instante e ainda espera.
func (m *Motor) Desde(ctx context.Context, desde int64) (any, bool) {
	linhas, err := m.b.Leitura.QueryContext(ctx, `SELECT p.id, f.nome, coalesce(json_extract(v.conteudo,'$.titulo'),''), p.versao>1 FROM perguntas p JOIN frentes f ON f.id=p.frente_id
		JOIN versoes v ON v.pergunta_id=p.id AND v.versao=p.versao WHERE p.estado='aberta' AND v.criada_em>? ORDER BY v.criada_em LIMIT 100`, desde)
	if err != nil {
		m.log.Error("avisos do celular", "erro", err)
		return nil, false
	}
	defer linhas.Close()
	var novas []decisoes.Chegada
	for linhas.Next() {
		var c decisoes.Chegada
		if err := linhas.Scan(&c.ID, &c.Frente, &c.Titulo, &c.Mudou); err != nil {
			m.log.Error("avisos do celular", "erro", err)
			return nil, false
		}
		novas = append(novas, c)
	}
	var aberto bool
	var esperando int
	if linhas.Err() != nil || len(novas) == 0 ||
		m.b.Leitura.QueryRowContext(ctx, `SELECT aviso_aberto, (SELECT count(*) FROM perguntas WHERE estado='aberta') FROM conta`).Scan(&aberto, &esperando) != nil {
		return nil, false
	}
	return m.montar(aberto, novas, esperando), true
}

type carga struct {
	Titulo string `json:"titulo"`
	Corpo  string `json:"corpo"`
	URL    string `json:"url"`
	Tag    string `json:"tag"`
	Em     int64  `json:"em,omitempty"`
}

// Testar manda um aviso na hora.
func (m *Motor) Testar(ctx context.Context, endereco string) error {
	var d Destino
	err := m.b.Leitura.QueryRowContext(ctx, `SELECT endereco, p256dh, auth FROM aparelhos WHERE endereco=?`, endereco).Scan(&d.Endereco, &d.P256dh, &d.Auth)
	if errors.Is(err, sql.ErrNoRows) {
		return contas.ErrNaoAchei
	}
	if err != nil {
		return err
	}
	corpo, _ := json.Marshal(Teste())
	if err := m.envia.Enviar(ctx, d, corpo, "teste"); err != nil {
		m.log.Warn("teste de aviso", "erro", err)
		return contas.Recusa("", "O aviso não saiu. Aparelho recém-ligado demora um pouco: tente de novo em um minuto.")
	}
	return nil
}

// ---- avisos ----

func (m *Motor) montar(aberto bool, novas []decisoes.Chegada, esperando int) carga {
	c := carga{URL: "/", Tag: "esperando", Em: time.Now().Unix()}
	if len(novas) == 1 {
		c.URL = "/p/" + novas[0].ID
	}
	switch {
	case len(novas) == 1 && aberto:
		c.Titulo, c.Corpo = novas[0].Frente, novas[0].Titulo
		if novas[0].Mudou {
			c.Corpo = "Mudou: " + c.Corpo
		}
	case len(novas) == 1:
		c.Titulo, c.Corpo = "Um agente precisa de você", "Abra para ver a pergunta."
	default:
		c.Titulo = fmt.Sprintf("%d perguntas novas", len(novas))
		if aberto {
			var f []string
			vistas := map[string]bool{}
			for _, n := range novas {
				if !vistas[n.Frente] {
					vistas[n.Frente] = true
					f = append(f, n.Frente)
				}
			}
			c.Corpo = strings.Join(f, ", ")
			if r := []rune(c.Corpo); len(r) > 140 {
				c.Corpo = string(r[:139]) + "…"
			}
		} else {
			c.Corpo = "Seus agentes estão esperando."
		}
	}
	if esperando > len(novas) {
		c.Corpo += fmt.Sprintf(" · %d esperando ao todo", esperando)
	}
	return c
}

func (m *Motor) enfileirar(ctx context.Context, novas []decisoes.Chegada) error {
	var aviso *carga
	err := m.b.Transacao(ctx, func(tx *sql.Tx) error {
		// Só avisa do que ainda espera: ele pode ter respondido nesse meio-tempo.
		vivas := novas[:0:0]
		vistas := map[string]bool{}
		for _, n := range novas {
			var viva bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM perguntas WHERE id=? AND estado='aberta')`, n.ID).Scan(&viva); err != nil {
				return err
			}
			if viva && !vistas[n.ID] {
				vistas[n.ID] = true
				vivas = append(vivas, n)
			}
		}
		if len(vivas) == 0 {
			return nil
		}
		var aberto bool
		var esperando int
		if err := tx.QueryRowContext(ctx, `SELECT aviso_aberto, (SELECT count(*) FROM perguntas WHERE estado='aberta') FROM conta`).Scan(&aberto, &esperando); err != nil {
			return err
		}
		c := m.montar(aberto, vivas, esperando)
		b, err := json.Marshal(c)
		if err != nil {
			return err
		}
		aviso = &c
		agora := time.Now().UnixMilli()
		_, err = tx.ExecContext(ctx, `INSERT INTO entregas (aparelho_id, carga, proxima_em, criada_em) SELECT id, ?, ?, ? FROM aparelhos`, string(b), agora, agora)
		return err
	})
	if err == nil && aviso != nil {
		m.NoAplicativo(*aviso)
	}
	return err
}

const maxTentativas = 6

func (m *Motor) entregar(ctx context.Context) error {
	agora := time.Now().UnixMilli()
	type item struct {
		id, aparelho, ligado int64
		vezes                int
		carga                string
		d                    Destino
	}
	if _, err := m.b.Escrita.ExecContext(ctx, `DELETE FROM entregas WHERE criada_em<?`, agora-12*3600*1000); err != nil {
		return err
	}
	linhas, err := m.b.Leitura.QueryContext(ctx, `SELECT e.id, a.id, a.criado_em, e.tentativas, e.carga, a.endereco, a.p256dh, a.auth FROM entregas e JOIN aparelhos a ON a.id=e.aparelho_id WHERE e.proxima_em<=? ORDER BY e.id LIMIT 24`, agora)
	if err != nil {
		return err
	}
	var itens []item
	for linhas.Next() {
		var x item
		if err := linhas.Scan(&x.id, &x.aparelho, &x.ligado, &x.vezes, &x.carga, &x.d.Endereco, &x.d.P256dh, &x.d.Auth); err != nil {
			linhas.Close()
			return err
		}
		itens = append(itens, x)
	}
	if err := errors.Join(linhas.Err(), linhas.Close()); err != nil {
		return err
	}
	for _, x := range itens {
		prazo, cancelar := context.WithTimeout(ctx, 15*time.Second)
		err := m.envia.Enviar(prazo, x.d, []byte(x.carga), "")
		cancelar()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var ep *erroPush
		switch {
		case err == nil:
			_, err = m.b.Escrita.ExecContext(ctx, `UPDATE aparelhos SET ultimo_ok=? WHERE id=?`, agora, x.aparelho)
			if err == nil {
				_, err = m.b.Escrita.ExecContext(ctx, `DELETE FROM entregas WHERE id=?`, x.id)
			}
		// O serviço demora a reconhecer aparelho recém-ligado e, nesse meio-tempo,
		// responde que ele não existe.
		case errors.Is(err, ErrSumiu) && agora-x.ligado > 600_000:
			_, err = m.b.Escrita.ExecContext(ctx, `DELETE FROM aparelhos WHERE id=?`, x.aparelho)
		case errors.As(err, &ep) && ep.definitivo(), x.vezes+1 >= maxTentativas:
			m.log.Warn("aviso não entregue", "erro", err)
			_, err = m.b.Escrita.ExecContext(ctx, `DELETE FROM entregas WHERE id=?`, x.id)
		default:
			_, err = m.b.Escrita.ExecContext(ctx, `UPDATE entregas SET tentativas=tentativas+1, proxima_em=? WHERE id=?`, agora+int64(15_000)<<(2*x.vezes), x.id)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Trabalhar entrega a fila e traz de volta as adiadas até o contexto acabar.
func (m *Motor) Trabalhar(ctx context.Context) {
	relogio := time.NewTicker(10 * time.Second)
	defer relogio.Stop()
	for ctx.Err() == nil {
		voltaram, err := m.d.Voltaram(ctx)
		if err != nil && ctx.Err() == nil {
			m.log.Error("trazer as adiadas", "erro", err)
		}
		m.mu.Lock()
		tem, urgente := len(m.novas) > 0, false
		for _, n := range m.novas {
			urgente = urgente || n.Urgente
		}
		m.mu.Unlock()
		if tem && !urgente {
			select {
			case <-ctx.Done():
				return
			case <-time.After(m.Junta):
			}
		}
		m.mu.Lock()
		novas := append(m.novas, voltaram...)
		m.novas = nil
		m.mu.Unlock()
		if len(novas) > 0 {
			if err := m.enfileirar(ctx, novas); err != nil && ctx.Err() == nil {
				m.log.Error("montar o aviso", "erro", err)
			}
		}
		if err := m.entregar(ctx); err != nil && ctx.Err() == nil {
			m.log.Error("fila de avisos", "erro", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-relogio.C:
		case <-m.acorda:
		}
	}
}
