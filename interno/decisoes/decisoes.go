// Package decisoes guarda as perguntas dos agentes e as respostas do dono, e
// garante que as duas pontas nunca se desencontrem.
//
// As regras que não podem quebrar:
//   - a resposta vale para a versão que a pessoa leu, e só para ela;
//   - uma pergunta tem no máximo uma resposta valendo (índice uma_resposta);
//   - agente nunca responde, e falta de resposta nunca vira sim;
//   - um sim para ação sem volta não é reaproveitado em outra pergunta.
package decisoes

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/flavio-cesar/aval/interno/banco"
	"github.com/flavio-cesar/aval/interno/contas"
)

const (
	Aberta     = "aberta"
	Adiada     = "adiada"
	Explicando = "explicando"
	Respondida = "respondida"
	Retirada   = "retirada"

	Sim     = "sim"
	Nao     = "nao"
	Texto   = "texto"
	Explica = "explica"
	// Escolheu é a resposta de uma escolha; Dispensa tira da lista sem decidir.
	Escolheu = "escolha"
	Dispensa = "dispensa"

	// Limites por agente. Folgados para uso normal, curtos para um laço sem fim.
	maxAbertas    = 80
	maxLetras     = 1_500_000 // somando tudo que espera resposta
	maxVersoes    = 60        // de uma pergunta
	maxVersoesDia = 1500
	maxFrentes    = 80
	// reserva é quanto uma entrega fica com quem buscou antes de ser oferecida
	// de novo, caso o agente tenha caído no meio.
	reserva = 2 * time.Minute
)

// Servico das decisões.
type Servico struct {
	b *banco.Banco
	// Agora é trocado nos testes.
	Agora func() time.Time
	// ParaDesfazer é quanto a resposta espera antes de o agente poder ler.
	ParaDesfazer, ParaDesfazerSemVolta time.Duration
	// Mudou avisa as telas. Chegou avisa o celular.
	Mudou  func()
	Chegou func(Chegada)
}

// Chegada é uma pergunta que passou a esperar pelo dono.
type Chegada struct {
	ID, Titulo, Frente string
	Urgente, Mudou     bool
}

// Novo prepara o serviço.
func Novo(b *banco.Banco) *Servico {
	return &Servico{b: b, Agora: time.Now, ParaDesfazer: 6 * time.Second, ParaDesfazerSemVolta: 10 * time.Second, Mudou: func() {}, Chegou: func(Chegada) {}}
}

func (s *Servico) agora() int64 { return s.Agora().UnixMilli() }

func sortearID(prefixo string) string {
	const letras = "abcdefghjkmnpqrstuvwxyz23456789"
	b := make([]byte, 8)
	rand.Read(b)
	for i := range b {
		b[i] = letras[int(b[i])%len(letras)]
	}
	return prefixo + string(b)
}

var nomesUrgencia = map[int]string{1: "quando_der", 2: "hoje", 3: "agora"}

func lerUrgencia(s string) (int, error) {
	switch strings.ReplaceAll(normalizar(s), " ", "_") {
	case "":
		return 2, nil
	case "agora":
		return 3, nil
	case "hoje":
		return 2, nil
	case "quando_der":
		return 1, nil
	}
	return 0, contas.Recusa("urgencia", "urgencia aceita agora, hoje ou quando_der.")
}

func lerConversa(s string) (string, error) {
	s = limpar(s, false)
	if n := utf8.RuneCountInString(s); n < 1 || n > 80 {
		return "", contas.Recusa("conversa", "Diga o nome da sua conversa, com até 80 letras, para a resposta voltar para você.")
	}
	return s, nil
}

// ---- lado do agente ----

// Pedido é o que o agente manda.
type Pedido struct {
	Conteudo
	Frente    string `json:"frente"`
	Icone     string `json:"icone,omitempty"`
	Assunto   string `json:"assunto,omitempty"`
	Urgencia  string `json:"urgencia,omitempty"`
	Conversa  string `json:"conversa,omitempty"`
	OQueMudou string `json:"o_que_mudou,omitempty"`
}

// Decidida é uma decisão antiga, com as palavras exatas.
type Decidida struct {
	Pergunta  string `json:"pergunta"`
	Titulo    string `json:"titulo"`
	Decisao   string `json:"decisao"`
	Palavras  string `json:"palavras"`
	DecididaE int64  `json:"decidida_em"`
	SemVolta  string `json:"sem_volta,omitempty"`
	Agente    string `json:"agente,omitempty"`
	// Escolhidas, quando a resposta foi uma escolha.
	Escolhidas []string `json:"escolhidas,omitempty"`
	conteudo   Conteudo
}

// LerCampos recusa campo desconhecido: um sem_volta mal escrito não pode sumir
// calado.
func LerCampos(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	err := d.Decode(v)
	if err == nil {
		return nil
	}
	if _, nome, ok := strings.Cut(err.Error(), "unknown field "); ok {
		return contas.Recusa(strings.Trim(nome, `"`), "Não conheço o campo "+nome+". Confira os nomes em https://github.com/flavio-cesar/aval/blob/main/docs/AGENTES.md")
	}
	var e *contas.Erro
	if errors.As(err, &e) {
		return e
	}
	return contas.Recusa("", "Um dos campos veio no formato errado.")
}

// Resultado de uma pergunta feita ou alterada.
type Resultado struct {
	ID         string    `json:"id,omitempty"`
	Versao     int       `json:"versao,omitempty"`
	Estado     string    `json:"estado"`
	SemVolta   string    `json:"sem_volta,omitempty"`
	JaDecidido *Decidida `json:"ja_decidido,omitempty"`
	Aviso      string    `json:"aviso,omitempty"`
}

type linhaPergunta struct {
	id, conversa, assunto, estado string
	frente, agente                int64
	versao, urgencia              int
}

const camposPergunta = `id, conversa, assunto, estado, frente_id, agente_id, versao, urgencia`

func lerPergunta(l interface{ Scan(...any) error }) (p linhaPergunta, err error) {
	err = l.Scan(&p.id, &p.conversa, &p.assunto, &p.estado, &p.frente, &p.agente, &p.versao, &p.urgencia)
	if errors.Is(err, sql.ErrNoRows) {
		err = contas.ErrNaoAchei
	}
	return
}

type valendo struct {
	id, tipo, texto string
	versao          int
	entregue        bool
	sai             int64
	corrige         sql.NullString
}

func respostaValendo(ctx context.Context, tx *sql.Tx, pergunta string) (*valendo, error) {
	var v valendo
	err := tx.QueryRowContext(ctx, `SELECT id, tipo, texto, versao, entregue_em IS NOT NULL, sai_em, corrige_id FROM respostas WHERE pergunta_id=? AND estado='valendo'`, pergunta).
		Scan(&v.id, &v.tipo, &v.texto, &v.versao, &v.entregue, &v.sai, &v.corrige)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &v, err
}

// correcaoPendente impede que uma mudança na pergunta engula um "pare" que o
// dono mandou depois de o agente já ter lido o sim.
func correcaoPendente(v *valendo) error {
	if v != nil && v.corrige.Valid && !v.entregue {
		return contas.Recusa("", "Ele mudou a resposta anterior. Busque a correção antes de mexer nesta pergunta.")
	}
	return nil
}

func executar(ctx context.Context, tx *sql.Tx, sqls string, args ...any) error {
	_, err := tx.ExecContext(ctx, sqls, args...)
	return err
}

func (s *Servico) visto(ctx context.Context, tx *sql.Tx, agente int64, conversa string, agora int64) error {
	if err := executar(ctx, tx, `UPDATE agentes SET visto_em=max(coalesce(visto_em,0),?) WHERE id=?`, agora, agente); err != nil {
		return err
	}
	if conversa == "" {
		return nil
	}
	if err := executar(ctx, tx, `INSERT INTO conversas (agente_id, nome, visto_em) VALUES (?,?,?) ON CONFLICT DO UPDATE SET visto_em=max(visto_em,excluded.visto_em)`, agente, conversa, agora); err != nil {
		return err
	}
	return executar(ctx, tx, `DELETE FROM conversas WHERE agente_id=?1 AND nome NOT IN (SELECT nome FROM conversas WHERE agente_id=?1 ORDER BY visto_em DESC, nome=?2 DESC LIMIT 500)`, agente, conversa)
}

func (s *Servico) prenderImagens(ctx context.Context, tx *sql.Tx, agente int64, pergunta string, ids []string) error {
	for _, id := range ids {
		r, err := tx.ExecContext(ctx, `UPDATE imagens SET pergunta_id=? WHERE id=? AND agente_id=? AND (pergunta_id IS NULL OR pergunta_id=?)`, pergunta, id, agente, pergunta)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n == 0 {
			return contas.Recusa("imagens", "Não achei a imagem "+id+". Envie de novo.")
		}
	}
	return nil
}

func novaVersao(ctx context.Context, tx *sql.Tx, agente int64, id string, versao int, c Conteudo, mudou string, agora int64) error {
	if versao > maxVersoes {
		return contas.Recusa("", "Essa pergunta já mudou vezes demais. Retire e faça outra.")
	}
	var hoje int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM versoes v JOIN perguntas p ON p.id=v.pergunta_id WHERE v.criada_em>? AND p.agente_id=?`, agora-24*3600*1000, agente).Scan(&hoje); err != nil {
		return err
	}
	if hoje >= maxVersoesDia {
		return contas.Recusa("", "Este agente já escreveu perguntas demais nas últimas 24 horas.")
	}
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	var letras int
	if err := tx.QueryRowContext(ctx, `SELECT coalesce(sum(length(v.conteudo)),0) FROM perguntas p JOIN versoes v ON v.pergunta_id=p.id AND v.versao=p.versao WHERE p.agente_id=? AND p.id<>? AND p.estado IN ('aberta','adiada','explicando')`, agente, id).Scan(&letras); err != nil {
		return err
	}
	if letras+utf8.RuneCount(b) > maxLetras {
		return contas.Recusa("", "Há texto demais esperando resposta. Retire o que não importa mais ou encurte.")
	}
	return executar(ctx, tx, `INSERT INTO versoes (pergunta_id, versao, conteudo, resumo, o_que_mudou, criada_em) VALUES (?,?,?,?,?,?)`, id, versao, string(b), c.resumo(), mudou, agora)
}

func conteudoDe(ctx context.Context, tx *sql.Tx, id string, versao int) (c Conteudo, err error) {
	var j string
	if err = tx.QueryRowContext(ctx, `SELECT conteudo FROM versoes WHERE pergunta_id=? AND versao=?`, id, versao).Scan(&j); err == nil {
		err = json.Unmarshal([]byte(j), &c)
	}
	return
}

const silencio = "Sem resposta ainda. Silêncio não é sim: siga com o que não depende disso."

// Perguntar cria a pergunta, ou devolve a que já existe, ou a decisão antiga.
func (s *Servico) Perguntar(ctx context.Context, ag contas.Agente, p Pedido) (Resultado, error) {
	var res Resultado
	conversa, err := lerConversa(p.Conversa)
	if err != nil {
		return res, err
	}
	urgencia, err := lerUrgencia(p.Urgencia)
	if err != nil {
		return res, err
	}
	if err := p.Conteudo.validar(); err != nil {
		return res, err
	}
	mudou := limpar(p.OQueMudou, false)
	if utf8.RuneCountInString(mudou) > 300 {
		return res, contas.Recusa("o_que_mudou", "o_que_mudou passou de 300 letras.")
	}
	assunto := normalizar(p.Assunto)
	if assunto == "" {
		assunto = normalizar(p.Titulo)
	}
	if assunto == "" || len(assunto) > 400 {
		return res, contas.Recusa("assunto", "Dê um assunto curto, em palavras.")
	}
	agora := s.agora()
	var chegou *Chegada
	err = s.b.Transacao(ctx, func(tx *sql.Tx) error {
		if err := s.visto(ctx, tx, ag.ID, conversa, agora); err != nil {
			return err
		}
		f, err := s.frente(ctx, tx, ag.ID, p.Frente, p.Icone, agora)
		if err != nil {
			return err
		}
		// A mesma conversa repetindo a mesma pergunta: não cria outra.
		atual, err := lerPergunta(tx.QueryRowContext(ctx, `SELECT `+camposPergunta+` FROM perguntas WHERE frente_id=? AND assunto=? AND agente_id=? AND conversa=? AND estado<>'retirada' ORDER BY criada_em DESC, id LIMIT 1`, f.id, assunto, ag.ID, conversa))
		if err != nil && !errors.Is(err, contas.ErrNaoAchei) {
			return err
		}
		if err == nil {
			v, err := respostaValendo(ctx, tx, atual.id)
			if err != nil {
				return err
			}
			if v != nil && v.tipo != Explica && v.sai > agora {
				res = Resultado{ID: atual.id, Versao: atual.versao, Estado: Aberta, Aviso: "Essa pergunta já está no painel. " + silencio}
				return nil
			}
			if atual.estado == Respondida && v != nil && !v.entregue && mudou == "" {
				res = Resultado{ID: atual.id, Versao: atual.versao, Estado: Respondida, Aviso: "Ele já respondeu essa pergunta e você ainda não leu. Busque a resposta."}
				return nil
			}
			if atual.estado != Respondida || (v != nil && !v.entregue) {
				res, chegou, err = s.alterar(ctx, tx, f.nome, atual, p.Conteudo, urgencia, mudou, agora)
				return err
			}
		}
		// Decisão antiga do mesmo agente: devolve em vez de perguntar de novo. Um
		// sim só volta para a mesma pergunta com a mesma consequência: "50 reais" e
		// "500 reais" têm títulos parecidos.
		if mudou == "" {
			d, err := decisaoAntiga(ctx, tx, f.id, assunto, ag.ID)
			if err != nil {
				return err
			}
			if d != nil && (d.Decisao == Nao || mesmaPergunta(d.conteudo, p.Conteudo)) {
				res = Resultado{Estado: "ja_decidido", JaDecidido: d, Aviso: "Ele já decidiu isso. Só pergunte de novo se algo mudou, e diga o quê em o_que_mudou."}
				return nil
			}
		}
		var abertas int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM perguntas WHERE agente_id=? AND estado IN ('aberta','adiada','explicando')`, ag.ID).Scan(&abertas); err != nil {
			return err
		}
		if abertas >= maxAbertas {
			return contas.Recusa("", "Já há perguntas demais esperando. Retire as que não importam mais.")
		}
		// Retirar e refazer com palavras mansas não tira a trava.
		if p.algumPerigo() == "" {
			var antes sql.NullString
			err := tx.QueryRowContext(ctx, `SELECT v.conteudo FROM perguntas q JOIN versoes v ON v.pergunta_id=q.id AND v.versao=q.versao WHERE q.frente_id=? AND q.assunto=? AND q.agente_id=? ORDER BY q.criada_em DESC LIMIT 1`, f.id, assunto, ag.ID).Scan(&antes)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			var c Conteudo
			if antes.Valid {
				if err := json.Unmarshal([]byte(antes.String), &c); err != nil {
					return err
				}
			}
			if x := c.algumPerigo(); x != "" {
				p.SemVolta, p.SemVoltaPor = x, "painel"
			}
		}
		id := sortearID("p-")
		if err := executar(ctx, tx, `INSERT INTO perguntas (id, frente_id, agente_id, conversa, assunto, versao, urgencia, estado, criada_em, mudou_em) VALUES (?,?,?,?,?,1,?,'aberta',?,?)`, id, f.id, ag.ID, conversa, assunto, urgencia, agora, agora); err != nil {
			return err
		}
		if err := novaVersao(ctx, tx, ag.ID, id, 1, p.Conteudo, mudou, agora); err != nil {
			return err
		}
		if err := s.prenderImagens(ctx, tx, ag.ID, id, p.Imagens); err != nil {
			return err
		}
		res = Resultado{ID: id, Versao: 1, Estado: Aberta, SemVolta: p.SemVolta, Aviso: silencio}
		chegou = &Chegada{ID: id, Titulo: p.Titulo, Frente: f.nome, Urgente: urgencia == 3}
		return nil
	})
	if err != nil {
		return Resultado{}, err
	}
	s.avisar(chegou)
	return res, nil
}

func (s *Servico) avisar(c *Chegada) {
	s.Mudou()
	if c != nil {
		s.Chegou(*c)
	}
}

// decisaoAntiga só devolve o que o agente já leu pelo caminho normal: se não,
// o dono desfaria uma resposta que já foi usada.
func decisaoAntiga(ctx context.Context, tx *sql.Tx, frente int64, assunto string, agente int64) (*Decidida, error) {
	var d Decidida
	var conteudo, escolhidas string
	err := tx.QueryRowContext(ctx, `SELECT p.id, v.conteudo->>'titulo', r.tipo, r.texto, r.criada_em, coalesce(v.conteudo->>'sem_volta',''), v.conteudo, r.escolhidas
		FROM respostas r JOIN perguntas p ON p.id=r.pergunta_id JOIN versoes v ON v.pergunta_id=r.pergunta_id AND v.versao=r.versao
		WHERE p.frente_id=? AND p.assunto=? AND p.agente_id=? AND p.estado='respondida' AND r.estado='valendo' AND r.tipo NOT IN ('explica','dispensa') AND r.entregue_em IS NOT NULL
		ORDER BY r.criada_em DESC LIMIT 1`, frente, assunto, agente).Scan(&d.Pergunta, &d.Titulo, &d.Decisao, &d.Palavras, &d.DecididaE, &d.SemVolta, &conteudo, &escolhidas)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err == nil {
		err = errors.Join(json.Unmarshal([]byte(conteudo), &d.conteudo), json.Unmarshal([]byte(escolhidas), &d.Escolhidas))
	}
	return &d, err
}

// mesmaPergunta é rígida de propósito: uma aprovação só volta sozinha para o
// mesmo título com as mesmas consequências, e nunca se houver perigo.
func mesmaPergunta(a, b Conteudo) bool {
	igual := func(x, y string) bool { return normalizar(x) == normalizar(y) }
	if a.algumPerigo() != "" || b.algumPerigo() != "" || !igual(a.Titulo, b.Titulo) || !igual(a.SeSim, b.SeSim) || !igual(a.Decisao, b.Decisao) || len(a.Opcoes) != len(b.Opcoes) {
		return false
	}
	for i := range a.Opcoes {
		if !igual(a.Opcoes[i].Nome, b.Opcoes[i].Nome) || !igual(a.Opcoes[i].Explica, b.Opcoes[i].Explica) {
			return false
		}
	}
	return true
}

// alterar troca o conteúdo de uma pergunta. Uma resposta que o agente ainda não
// leu deixa de valer, porque foi dada para outro texto.
func (s *Servico) alterar(ctx context.Context, tx *sql.Tx, frente string, p linhaPergunta, c Conteudo, urgencia int, mudou string, agora int64) (Resultado, *Chegada, error) {
	antes, err := conteudoDe(ctx, tx, p.id, p.versao)
	if err != nil {
		return Resultado{}, nil, err
	}
	// A trava não sai com uma troca de palavras: a ação por trás é a mesma.
	if x := antes.algumPerigo(); x != "" && c.algumPerigo() == "" {
		c.SemVolta, c.SemVoltaPor = x, "painel"
	}
	if string(antes.resumo()) == string(c.resumo()) {
		if urgencia != p.urgencia {
			err = executar(ctx, tx, `UPDATE perguntas SET urgencia=? WHERE id=?`, urgencia, p.id)
		}
		return Resultado{ID: p.id, Versao: p.versao, Estado: p.estado, SemVolta: c.SemVolta, Aviso: "Nada mudou no texto. " + silencio}, nil, err
	}
	v, err := respostaValendo(ctx, tx, p.id)
	if err != nil {
		return Resultado{}, nil, err
	}
	if err := correcaoPendente(v); err != nil {
		return Resultado{}, nil, err
	}
	if v != nil {
		if v.entregue && v.tipo != Explica && mudou == "" {
			return Resultado{}, nil, contas.Recusa("o_que_mudou", "Ele já respondeu essa pergunta e você já leu. Para perguntar de novo, diga em o_que_mudou o que é diferente agora.")
		}
		estado := "vencida"
		if v.entregue {
			estado = "encerrada"
		}
		if err := executar(ctx, tx, `UPDATE respostas SET estado=? WHERE id=?`, estado, v.id); err != nil {
			return Resultado{}, nil, err
		}
	}
	nova := p.versao + 1
	if err := novaVersao(ctx, tx, p.agente, p.id, nova, c, mudou, agora); err != nil {
		return Resultado{}, nil, err
	}
	if err := s.prenderImagens(ctx, tx, p.agente, p.id, c.Imagens); err != nil {
		return Resultado{}, nil, err
	}
	if err := executar(ctx, tx, `UPDATE perguntas SET versao=?, urgencia=?, estado='aberta', volta_em=NULL, mudou_em=? WHERE id=?`, nova, urgencia, agora, p.id); err != nil {
		return Resultado{}, nil, err
	}
	r := Resultado{ID: p.id, Versao: nova, Estado: Aberta, SemVolta: c.SemVolta, Aviso: silencio}
	if v != nil && !v.entregue {
		r.Aviso = "Ele tinha respondido a versão anterior. A resposta não vale para o texto novo, então a pergunta voltou para ele."
	}
	return r, &Chegada{ID: p.id, Titulo: c.Titulo, Frente: frente, Urgente: urgencia == 3, Mudou: true}, nil
}

// doAgente busca uma pergunta que seja mesmo deste agente.
func doAgente(ctx context.Context, tx *sql.Tx, ag contas.Agente, id string) (linhaPergunta, error) {
	return lerPergunta(tx.QueryRowContext(ctx, `SELECT `+camposPergunta+` FROM perguntas WHERE id=? AND agente_id=?`, id, ag.ID))
}

// Atualizar recebe só os campos que mudaram, em JSON.
func (s *Servico) Atualizar(ctx context.Context, ag contas.Agente, id string, campos json.RawMessage) (res Resultado, err error) {
	var chegou *Chegada
	agora := s.agora()
	err = s.b.Transacao(ctx, func(tx *sql.Tx) error {
		p, err := doAgente(ctx, tx, ag, id)
		if err != nil {
			return err
		}
		if err := s.visto(ctx, tx, ag.ID, p.conversa, agora); err != nil {
			return err
		}
		if p.estado == Retirada {
			return contas.Recusa("", "Essa pergunta foi retirada. Faça outra.")
		}
		c, err := conteudoDe(ctx, tx, id, p.versao)
		if err != nil {
			return err
		}
		// O que o painel concluiu sozinho é recalculado para o texto novo.
		if c.SemVoltaPor == "painel" {
			c.SemVolta = ""
		}
		x := Pedido{Conteudo: c, Urgencia: nomesUrgencia[p.urgencia]}
		// Listas são trocadas inteiras: sem isto, o JSON novo reaproveitaria itens antigos.
		var tem map[string]json.RawMessage
		if json.Unmarshal(campos, &tem) != nil {
			return contas.Recusa("", "Mande os campos que mudaram em JSON.")
		}
		for nome, zerar := range map[string]func(){"links": func() { x.Links = nil }, "opcoes": func() { x.Opcoes = nil }, "imagens": func() { x.Imagens = nil }} {
			if _, ok := tem[nome]; ok {
				zerar()
			}
		}
		if err := LerCampos(campos, &x); err != nil {
			return err
		}
		if err := x.Conteudo.validar(); err != nil {
			return err
		}
		urgencia, err := lerUrgencia(x.Urgencia)
		if err != nil {
			return err
		}
		mudou := limpar(x.OQueMudou, false)
		if utf8.RuneCountInString(mudou) > 300 {
			return contas.Recusa("o_que_mudou", "o_que_mudou passou de 300 letras.")
		}
		var frente string
		if err := tx.QueryRowContext(ctx, `SELECT nome FROM frentes WHERE id=?`, p.frente).Scan(&frente); err != nil {
			return err
		}
		res, chegou, err = s.alterar(ctx, tx, frente, p, x.Conteudo, urgencia, mudou, agora)
		return err
	})
	if err != nil {
		return Resultado{}, err
	}
	s.avisar(chegou)
	return res, nil
}

// Retirar tira da frente do dono uma pergunta que perdeu o sentido.
func (s *Servico) Retirar(ctx context.Context, ag contas.Agente, id, motivo string) error {
	motivo = limpar(motivo, false)
	if n := utf8.RuneCountInString(motivo); n < 1 || n > 300 {
		return contas.Recusa("motivo", "Diga em uma frase por que a pergunta não precisa mais dele.")
	}
	agora := s.agora()
	err := s.b.Transacao(ctx, func(tx *sql.Tx) error {
		p, err := doAgente(ctx, tx, ag, id)
		if err != nil {
			return err
		}
		if err := s.visto(ctx, tx, ag.ID, p.conversa, agora); err != nil {
			return err
		}
		v, err := respostaValendo(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := correcaoPendente(v); err != nil {
			return err
		}
		if p.estado == Respondida {
			return contas.Recusa("", "Ele já respondeu essa. Leia a resposta em vez de retirar.")
		}
		if v != nil {
			if err := executar(ctx, tx, `UPDATE respostas SET estado='encerrada' WHERE id=?`, v.id); err != nil {
				return err
			}
		}
		return executar(ctx, tx, `UPDATE perguntas SET estado='retirada', volta_em=NULL, motivo=?, mudou_em=? WHERE id=?`, motivo, agora, id)
	})
	if err == nil {
		s.Mudou()
	}
	return err
}

// Entrega é a resposta que chega ao agente.
type Entrega struct {
	Resposta     string    `json:"resposta"`
	Pergunta     string    `json:"pergunta"`
	Versao       int       `json:"versao"`
	Titulo       string    `json:"titulo"`
	Frente       string    `json:"frente"`
	Decisao      string    `json:"decisao"`
	Palavras     string    `json:"palavras"`
	Escolhidas   []string  `json:"escolhidas,omitempty"`
	TextoFinal   string    `json:"texto_final,omitempty"` // o texto para revisar, como ele deixou
	Autoriza     bool      `json:"autoriza"`
	SemVolta     string    `json:"sem_volta,omitempty"`
	RespondidaEm int64     `json:"respondida_em"`
	Repetida     bool      `json:"repetida,omitempty"`
	Corrige      *Decidida `json:"corrige,omitempty"`
	Como         string    `json:"como_agir"`
}

func comoAgir(e Entrega) string {
	switch {
	case e.Corrige != nil:
		return "Ele mudou de ideia: esta resposta substitui a anterior. Se já agiu, pare e conte o que foi feito."
	case e.Decisao == Dispensa:
		return "Ele tirou essa pergunta da lista sem decidir. Não é sim: não faça, e não pergunte de novo sem algo novo."
	case e.Decisao == Escolheu && e.SemVolta != "":
		return "Ele escolheu e confirmou. Vale só o que está em escolhidas, só para esta pergunta."
	case e.Decisao == Escolheu:
		return "Siga só o que está em escolhidas, e as palavras dele se houver."
	case e.Decisao == Explica:
		return "Ele não entendeu a pergunta. Reescreva com atualizar_pergunta, em palavras mais simples, e espere."
	case e.Decisao == Nao:
		return "Ele disse não. Não faça, e siga as palavras dele se houver."
	case e.Decisao == Texto && e.SemVolta != "":
		return "Ele escreveu em vez de aprovar. Siga as palavras. A ação sem volta continua sem autorização: se ainda precisar dela, atualize a pergunta."
	case e.Decisao == Texto:
		return "Siga as palavras dele como estão. Se não respondem à pergunta, atualize a pergunta."
	case e.SemVolta != "":
		return "Autorizado só para esta pergunta, nesta versão. Não vale para outra ação parecida."
	}
	return "Autorizado como descrito em se_sim. Se ele escreveu algo, siga as palavras dele."
}

// Filtro diz quais respostas o agente quer.
type Filtro struct {
	IDs      []string // vazio: todas da conversa
	Conversa string
	// SoLiberadas: quem fica esperando só recebe o que ele mandou entregar. Quem
	// busca na hora leva tudo que está pronto, porque foi ele que pediu.
	SoLiberadas bool
}

// Buscar entrega as respostas prontas. Cada uma sai para um leitor só; se ele
// não confirmar, volta a ser oferecida depois da reserva, marcada como repetida.
func (s *Servico) Buscar(ctx context.Context, ag contas.Agente, f Filtro) ([]Entrega, error) {
	conversa, err := lerConversa(f.Conversa)
	if err != nil {
		return nil, err
	}
	if len(f.IDs) > 100 {
		return nil, contas.Recusa("ids", "Peça até 100 respostas por vez.")
	}
	ids, _ := json.Marshal(append([]string{}, f.IDs...))
	agora := s.agora()
	// Espiar antes evita uma escrita por segundo enquanto o agente espera.
	const prontas = `SELECT r.id FROM respostas r JOIN perguntas p ON p.id=r.pergunta_id
		WHERE r.estado='valendo' AND r.confirmada_em IS NULL AND r.sai_em<=?1 AND coalesce(r.reservada_ate,0)<=?1 AND p.agente_id=?2 AND p.lixeira_em IS NULL
		AND (?6=0 OR r.liberada_em IS NOT NULL)
		AND CASE WHEN json_array_length(?3)>0 THEN p.id IN (SELECT value FROM json_each(?3)) ELSE p.conversa=?4 END`
	var tem bool
	if err := s.b.Leitura.QueryRowContext(ctx, `SELECT EXISTS(`+prontas+`)`, agora, ag.ID, string(ids), conversa, 0, f.SoLiberadas).Scan(&tem); err != nil {
		return nil, err
	}
	saida := []Entrega{}
	if !tem {
		return saida, nil
	}
	err = s.b.Transacao(ctx, func(tx *sql.Tx) error {
		if err := s.visto(ctx, tx, ag.ID, conversa, agora); err != nil {
			return err
		}
		linhas, err := tx.QueryContext(ctx, `UPDATE respostas SET entregue_em=coalesce(entregue_em,?1), entregue_para=?4, entregas=entregas+1, reservada_ate=?1+?5 WHERE id IN (`+prontas+`) RETURNING id`, agora, ag.ID, string(ids), conversa, reserva.Milliseconds(), f.SoLiberadas)
		if err != nil {
			return err
		}
		var prontas []string
		for linhas.Next() {
			var id string
			if err := linhas.Scan(&id); err != nil {
				linhas.Close()
				return err
			}
			prontas = append(prontas, id)
		}
		if err := errors.Join(linhas.Err(), linhas.Close()); err != nil {
			return err
		}
		for _, id := range prontas {
			e, err := montarEntrega(ctx, tx, id)
			if err != nil {
				return err
			}
			saida = append(saida, e)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(saida) > 0 {
		s.Mudou()
	}
	return saida, nil
}

func montarEntrega(ctx context.Context, tx *sql.Tx, id string) (Entrega, error) {
	var e Entrega
	var entregas int
	var corrige sql.NullString
	var conteudo, escolhidas string
	err := tx.QueryRowContext(ctx, `SELECT r.id, r.pergunta_id, r.versao, v.conteudo->>'titulo', f.nome, r.tipo, r.texto, coalesce(v.conteudo->>'sem_volta',''), r.criada_em, r.entregas, r.corrige_id, v.conteudo, r.escolhidas, r.texto_final
		FROM respostas r JOIN perguntas p ON p.id=r.pergunta_id JOIN frentes f ON f.id=p.frente_id JOIN versoes v ON v.pergunta_id=r.pergunta_id AND v.versao=r.versao WHERE r.id=?`, id).
		Scan(&e.Resposta, &e.Pergunta, &e.Versao, &e.Titulo, &e.Frente, &e.Decisao, &e.Palavras, &e.SemVolta, &e.RespondidaEm, &entregas, &corrige, &conteudo, &escolhidas, &e.TextoFinal)
	if err != nil {
		return e, err
	}
	var c Conteudo
	if err := errors.Join(json.Unmarshal([]byte(conteudo), &c), json.Unmarshal([]byte(escolhidas), &e.Escolhidas)); err != nil {
		return e, err
	}
	if e.Decisao == Escolheu {
		e.SemVolta = c.perigo(Escolheu, e.Escolhidas)
	}
	e.Repetida, e.Autoriza = entregas > 1, e.Decisao == Sim || e.Decisao == Escolheu
	if corrige.Valid {
		var d Decidida
		if err := tx.QueryRowContext(ctx, `SELECT pergunta_id, tipo, texto, criada_em FROM respostas WHERE id=?`, corrige.String).Scan(&d.Pergunta, &d.Decisao, &d.Palavras, &d.DecididaE); err != nil {
			return e, err
		}
		d.Titulo = e.Titulo
		e.Corrige = &d
	}
	e.Como = comoAgir(e)
	return e, nil
}

// Confirmar encerra a entrega: a resposta não é mais oferecida.
func (s *Servico) Confirmar(ctx context.Context, ag contas.Agente, respostas []string) (int64, error) {
	if len(respostas) == 0 {
		return 0, nil
	}
	b, _ := json.Marshal(respostas)
	r, err := s.b.Escrita.ExecContext(ctx, `UPDATE respostas SET confirmada_em=? WHERE id IN (SELECT value FROM json_each(?)) AND entregue_em IS NOT NULL AND confirmada_em IS NULL
		AND pergunta_id IN (SELECT id FROM perguntas WHERE agente_id=?)`, s.agora(), string(b), ag.ID)
	if err != nil {
		return 0, err
	}
	n, err := r.RowsAffected()
	if n > 0 {
		s.Mudou()
	}
	return n, err
}

// Situacao de uma pergunta para o agente que a fez.
type Situacao struct {
	ID       string    `json:"id"`
	Frente   string    `json:"frente"`
	Titulo   string    `json:"titulo"`
	Versao   int       `json:"versao"`
	Conversa string    `json:"conversa"`
	Estado   string    `json:"estado"`
	VoltaEm  *int64    `json:"volta_em,omitempty"`
	CriadaEm int64     `json:"criada_em"`
	Resposta *Decidida `json:"resposta_ja_entregue,omitempty"`
}

// Minhas lista as perguntas do agente. Resposta que ainda não foi buscada
// aparece só como respondida, para sair sempre pelo mesmo caminho.
func (s *Servico) Minhas(ctx context.Context, ag contas.Agente, ids []string, conversa string, todas bool) ([]Situacao, error) {
	j, _ := json.Marshal(append([]string{}, ids...))
	linhas, err := s.b.Leitura.QueryContext(ctx, `SELECT p.id, f.nome, v.conteudo->>'titulo', p.versao, p.conversa, CASE WHEN p.estado='adiada' AND p.volta_em<=?1 THEN 'aberta' WHEN r.sai_em>?1 THEN 'aberta' ELSE p.estado END, p.volta_em, p.criada_em,
			r.tipo, r.texto, r.criada_em, r.entregue_em IS NOT NULL, r.escolhidas
		FROM perguntas p JOIN frentes f ON f.id=p.frente_id JOIN versoes v ON v.pergunta_id=p.id AND v.versao=p.versao LEFT JOIN respostas r ON r.pergunta_id=p.id AND r.estado='valendo'
		WHERE p.agente_id=?2 AND CASE WHEN json_array_length(?3)>0 THEN p.id IN (SELECT value FROM json_each(?3)) ELSE (?4='' OR p.conversa=?4) AND (?5 OR p.estado IN ('aberta','adiada','explicando') OR (p.estado='respondida' AND r.confirmada_em IS NULL)) END
		ORDER BY p.criada_em DESC LIMIT 200`, s.agora(), ag.ID, string(j), conversa, todas)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	saida := []Situacao{}
	for linhas.Next() {
		var x Situacao
		var tipo, texto, escolhidas sql.NullString
		var em sql.NullInt64
		var entregue sql.NullBool
		if err := linhas.Scan(&x.ID, &x.Frente, &x.Titulo, &x.Versao, &x.Conversa, &x.Estado, &x.VoltaEm, &x.CriadaEm, &tipo, &texto, &em, &entregue, &escolhidas); err != nil {
			return nil, err
		}
		if entregue.Bool {
			x.Resposta = &Decidida{Pergunta: x.ID, Titulo: x.Titulo, Decisao: tipo.String, Palavras: texto.String, DecididaE: em.Int64}
			if err := json.Unmarshal([]byte(escolhidas.String), &x.Resposta.Escolhidas); err != nil {
				return nil, err
			}
		}
		saida = append(saida, x)
	}
	return saida, linhas.Err()
}

// Decisoes procura no que o dono já respondeu a este agente.
func (s *Servico) Decisoes(ctx context.Context, ag contas.Agente, busca string) ([]Decidida, error) {
	linhas, err := s.b.Leitura.QueryContext(ctx, `SELECT p.id, v.conteudo->>'titulo', r.tipo, r.texto, r.criada_em, r.escolhidas, f.nome || ' ' || p.assunto
		FROM respostas r JOIN perguntas p ON p.id=r.pergunta_id JOIN frentes f ON f.id=p.frente_id JOIN versoes v ON v.pergunta_id=r.pergunta_id AND v.versao=r.versao
		WHERE p.agente_id=? AND r.estado='valendo' AND r.tipo NOT IN ('explica','dispensa') AND r.entregue_em IS NOT NULL ORDER BY r.criada_em DESC LIMIT 2000`, ag.ID)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	quero := palavras(busca)
	saida := []Decidida{}
	for linhas.Next() && len(saida) < 30 {
		var d Decidida
		var resto, escolhidas string
		if err := linhas.Scan(&d.Pergunta, &d.Titulo, &d.Decisao, &d.Palavras, &d.DecididaE, &escolhidas, &resto); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(escolhidas), &d.Escolhidas); err != nil {
			return nil, err
		}
		if contemTodas(d.Titulo+" "+strings.Join(d.Escolhidas, " ")+" "+d.Palavras+" "+resto, quero) {
			saida = append(saida, d)
		}
	}
	return saida, linhas.Err()
}

func contemTodas(texto string, quero map[string]bool) bool {
	t := normalizar(texto)
	for p := range quero {
		if !strings.Contains(t, p) {
			return false
		}
	}
	return true
}
