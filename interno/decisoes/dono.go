package decisoes

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/flavio-cesar/aval/interno/contas"
)

// Conflito acontece quando a tela da pessoa estava atrasada. Nada é gravado.
type Conflito struct {
	// Motivo: mudou, respondida, retirada ou lida.
	Motivo string
	Texto  string
}

func (c *Conflito) Error() string { return c.Texto }

// ErrConfirmar pede o segundo passo de uma ação sem volta.
var ErrConfirmar = errors.New("ação sem volta precisa de confirmação")

// NovaResposta é o que a tela manda.
type NovaResposta struct {
	Versao    int    `json:"versao"`
	Tipo      string `json:"tipo"`
	Texto     string `json:"texto"`
	Confirmou bool   `json:"confirmou"`
	Chave     string `json:"chave"`
	Corrige   string `json:"corrige"`
	// Viu diz que ele tocou em "entendi" depois de o texto mudar.
	Viu bool `json:"viu"`
	// Escolhidas são os nomes das opções. TextoFinal é o texto que ele revisou.
	Escolhidas []string `json:"escolhidas"`
	TextoFinal string   `json:"textoFinal"`
}

// Resposta como a tela do dono vê.
type Resposta struct {
	ID           string   `json:"id"`
	Versao       int      `json:"versao"`
	Tipo         string   `json:"tipo"`
	Texto        string   `json:"texto"`
	Escolhidas   []string `json:"escolhidas"`
	TextoFinal   string   `json:"textoFinal"`
	Estado       string   `json:"estado"`
	CriadaEm     int64    `json:"criadaEm"`
	SaiEm        int64    `json:"saiEm"`
	LiberadaEm   *int64   `json:"liberadaEm"` // ele mandou entregar
	EntregueEm   *int64   `json:"entregueEm"`
	ConfirmadaEm *int64   `json:"confirmadaEm"`
}

// Responder grava a decisão. Repetir a mesma chave devolve a mesma resposta,
// então o celular pode reenviar sem medo quando a internet volta.
func (s *Servico) Responder(ctx context.Context, id string, n NovaResposta) (Resposta, error) {
	var r Resposta
	switch n.Tipo {
	case Sim, Nao, Texto, Explica, Escolheu, Dispensa:
	default:
		return r, contas.Recusa("tipo", "Resposta desconhecida.")
	}
	if len(n.Chave) < 16 || len(n.Chave) > 64 {
		return r, contas.Recusa("chave", "Falta a identificação da resposta. Recarregue a tela.")
	}
	if (n.Tipo == Escolheu) != (len(n.Escolhidas) > 0) {
		return r, contas.Recusa("escolhidas", "Escolha pelo menos uma opção.")
	}
	n.TextoFinal = strings.ReplaceAll(strings.ToValidUTF8(n.TextoFinal, ""), "\x00", "")
	if utf8.RuneCountInString(n.TextoFinal) > 20000 {
		return r, contas.Recusa("textoFinal", "O texto revisado passou de 20.000 letras.")
	}
	// As palavras da pessoa vão como ela escreveu. Só sai o que não é texto.
	n.Texto = strings.ReplaceAll(strings.ToValidUTF8(n.Texto, ""), "\x00", "")
	if utf8.RuneCountInString(n.Texto) > 8000 {
		return r, contas.Recusa("texto", "O texto passou de 8.000 letras.")
	}
	if strings.TrimSpace(n.Texto) == "" {
		if n.Texto = ""; n.Tipo == Texto {
			return r, contas.Recusa("texto", "Escreva a resposta.")
		}
	}
	err := s.b.Transacao(ctx, func(tx *sql.Tx) error {
		// A hora é lida depois da vez no banco: a fila não come o prazo de desfazer.
		agora := s.agora()
		var dona, tipo string
		err := tx.QueryRowContext(ctx, `SELECT id, pergunta_id, tipo FROM respostas WHERE chave=?`, n.Chave).Scan(&r.ID, &dona, &tipo)
		if err == nil {
			if dona != id || tipo != n.Tipo {
				return contas.Recusa("chave", "Essa resposta já foi usada em outra pergunta. Recarregue a tela.")
			}
			r, err = lerResposta(ctx, tx, r.ID)
			return err
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		p, err := lerPergunta(tx.QueryRowContext(ctx, `SELECT `+camposPergunta+` FROM perguntas WHERE id=?`, id))
		if err != nil {
			return err
		}
		if p.estado == Retirada {
			return &Conflito{"retirada", "O agente retirou essa pergunta. Sua resposta não foi enviada."}
		}
		if p.versao != n.Versao {
			return &Conflito{"mudou", "A pergunta mudou depois que você abriu. Leia a versão nova antes de responder."}
		}
		var lida sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT lida_versao FROM perguntas WHERE id=?`, id).Scan(&lida); err != nil {
			return err
		}
		if lida.Valid && int(lida.Int64) < p.versao && !n.Viu {
			return &Conflito{"mudou", "A pergunta mudou depois que você leu. Veja o que mudou antes de responder."}
		}
		v, err := respostaValendo(ctx, tx, id)
		if err != nil {
			return err
		}
		c, err := conteudoDe(ctx, tx, id, p.versao)
		if err != nil {
			return err
		}
		if err := conferirResposta(c, &n); err != nil {
			return err
		}
		perigo := c.perigo(n.Tipo, n.Escolhidas) != ""
		if perigo && !n.Confirmou {
			return ErrConfirmar
		}
		var corrige any
		if v != nil {
			estado := "desfeita"
			switch {
			case v.tipo == Explica: // decidiu sem esperar a explicação
				if v.entregue {
					estado = "encerrada"
				}
				// Se o agente já leu um sim antes, este não continua sendo correção dele.
				if v.corrige.Valid {
					corrige = v.corrige.String
				}
			case n.Corrige != v.id:
				return &Conflito{"respondida", "Essa pergunta já foi respondida em outra tela."}
			case v.entregue:
				estado, corrige = "corrigida", v.id
			case v.corrige.Valid: // trocou a correção antes de o agente ler
				corrige = v.corrige.String
			}
			if err := executar(ctx, tx, `UPDATE respostas SET estado=? WHERE id=?`, estado, v.id); err != nil {
				return err
			}
		} else if n.Corrige != "" {
			return &Conflito{"mudou", "Essa resposta não está mais valendo. Veja a pergunta de novo."}
		}
		espera := s.ParaDesfazer
		if perigo {
			espera = s.ParaDesfazerSemVolta
		}
		r.ID = sortearID("r-")
		if err := executar(ctx, tx, `INSERT INTO respostas (id, pergunta_id, versao, tipo, texto, escolhidas, texto_final, confirmou, estado, chave, corrige_id, criada_em, sai_em, liberada_em) VALUES (?1,?2,?3,?4,?5,?6,?7,?8,'valendo',?9,?10,?11,?12, CASE WHEN ?10 IS NOT NULL OR (SELECT acumular=0 FROM conta) THEN ?12 END)`,
			r.ID, id, n.Versao, n.Tipo, n.Texto, listaJSON(n.Escolhidas), n.TextoFinal, n.Confirmou, n.Chave, corrige, agora, agora+espera.Milliseconds()); err != nil {
			return err
		}
		estado := Respondida
		if n.Tipo == Explica {
			estado = Explicando
		}
		if err := executar(ctx, tx, `UPDATE perguntas SET estado=?, volta_em=NULL, mudou_em=?, lida_versao=? WHERE id=?`, estado, agora, p.versao, id); err != nil {
			return err
		}
		r, err = lerResposta(ctx, tx, r.ID)
		return err
	})
	var c *Conflito
	if errors.As(err, &c) && c.Motivo == "mudou" { // respondeu a versão velha: foi essa que ele leu
		return Resposta{}, errors.Join(err, s.Ler(ctx, id, n.Versao, false))
	}
	if err != nil {
		return Resposta{}, err
	}
	s.Mudou()
	return r, nil
}

// conferirResposta vê se a resposta cabe na pergunta. Escrever, recusar, pedir
// explicação e dispensar cabem em qualquer uma.
func conferirResposta(c Conteudo, n *NovaResposta) error {
	switch n.Tipo {
	case Sim:
		if c.Tipo != "" && c.Tipo != SimNao {
			return contas.Recusa("tipo", "Essa pergunta não é de sim ou não.")
		}
	case Escolheu:
		if len(c.Opcoes) == 0 || len(n.Escolhidas) > 1 && c.Tipo != Varias {
			return contas.Recusa("escolhidas", "Escolha uma opção só.")
		}
		// Na ordem da pergunta, sem repetir.
		var certas []string
		for _, o := range c.Opcoes {
			if slices.Contains(n.Escolhidas, o.Nome) {
				certas = append(certas, o.Nome)
			}
		}
		if len(certas) != len(n.Escolhidas) {
			return contas.Recusa("escolhidas", "Uma das opções não existe mais. Veja a pergunta de novo.")
		}
		n.Escolhidas = certas
	}
	if c.Texto == "" || n.TextoFinal == c.Texto {
		n.TextoFinal = ""
	}
	return nil
}

func listaJSON(l []string) string {
	b, _ := json.Marshal(append([]string{}, l...))
	return string(b)
}

const camposResposta = `id, versao, tipo, texto, escolhidas, texto_final, estado, criada_em, sai_em, liberada_em, entregue_em, confirmada_em`

func lerResposta(ctx context.Context, tx *sql.Tx, id string) (r Resposta, err error) {
	var j string
	err = tx.QueryRowContext(ctx, `SELECT `+camposResposta+` FROM respostas WHERE id=?`, id).Scan(&r.ID, &r.Versao, &r.Tipo, &r.Texto, &j, &r.TextoFinal, &r.Estado, &r.CriadaEm, &r.SaiEm, &r.LiberadaEm, &r.EntregueEm, &r.ConfirmadaEm)
	if err == nil {
		err = json.Unmarshal([]byte(j), &r.Escolhidas)
	}
	return
}

// Ler marca o que ele aceitou como lido. Abrir uma pergunta pela primeira vez
// basta; se ela mudou depois disso, só vale com viu, que é o toque em "entendi".
func (s *Servico) Ler(ctx context.Context, id string, versao int, viu bool) error {
	// Lida sem internet, a versão pode chegar aqui já velha: é ela que conta.
	r, err := s.b.Escrita.ExecContext(ctx, `UPDATE perguntas SET lida_versao=?1 WHERE id=?2 AND CASE WHEN ?3 THEN versao=?1 ELSE lida_versao IS NULL AND ?1 BETWEEN 1 AND versao END`, versao, id, viu)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 && viu {
		return &Conflito{"mudou", "A pergunta mudou de novo. Veja a versão nova."}
	}
	return nil
}

// Desfazer só funciona enquanto o agente não leu. Depois disso, o caminho é
// mandar uma correção.
func (s *Servico) Desfazer(ctx context.Context, resposta string) error {
	err := s.b.Transacao(ctx, func(tx *sql.Tx) error {
		var pergunta, estado string
		var entregue bool
		var versao int
		err := tx.QueryRowContext(ctx, `SELECT pergunta_id, estado, entregue_em IS NOT NULL, versao FROM respostas WHERE id=?`, resposta).Scan(&pergunta, &estado, &entregue, &versao)
		if errors.Is(err, sql.ErrNoRows) {
			return contas.ErrNaoAchei
		}
		if err != nil {
			return err
		}
		if estado == "desfeita" {
			return nil
		}
		if estado != "valendo" {
			return &Conflito{"mudou", "Essa resposta não está mais valendo."}
		}
		if entregue {
			return &Conflito{"lida", "O agente já leu. Mande uma correção."}
		}
		if err := executar(ctx, tx, `UPDATE respostas SET estado='desfeita' WHERE id=?`, resposta); err != nil {
			return err
		}
		volta := Aberta
		// Volta a valer a última que o agente leu desta versão, seja um sim ou um
		// pedido de explicação.
		var antes, tipo string
		err = tx.QueryRowContext(ctx, `SELECT id, tipo FROM respostas WHERE pergunta_id=? AND versao=? AND entregue_em IS NOT NULL AND estado IN ('corrigida','encerrada') ORDER BY criada_em DESC, rowid DESC LIMIT 1`, pergunta, versao).Scan(&antes, &tipo)
		if err == nil {
			if volta = Respondida; tipo == Explica {
				volta = Explicando
			}
			err = executar(ctx, tx, `UPDATE respostas SET estado='valendo' WHERE id=?`, antes)
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		return executar(ctx, tx, `UPDATE perguntas SET estado=?, mudou_em=? WHERE id=?`, volta, s.agora(), pergunta)
	})
	if err == nil {
		s.Mudou()
	}
	return err
}

// Adiar guarda para depois. Com ate zero, a pergunta volta agora.
func (s *Servico) Adiar(ctx context.Context, id string, versao int, ate int64) error {
	agora := s.agora()
	if ate != 0 && (ate < agora+30_000 || ate > agora+90*24*3600*1000) {
		return contas.Recusa("ate", "Escolha um horário daqui para a frente, em até 90 dias.")
	}
	err := s.b.Transacao(ctx, func(tx *sql.Tx) error {
		p, err := lerPergunta(tx.QueryRowContext(ctx, `SELECT `+camposPergunta+` FROM perguntas WHERE id=?`, id))
		if err != nil {
			return err
		}
		if p.versao != versao {
			return &Conflito{"mudou", "A pergunta mudou depois que você abriu. Leia a versão nova."}
		}
		if p.estado != Aberta && p.estado != Adiada {
			return &Conflito{"respondida", "Essa pergunta não está mais esperando você."}
		}
		if ate == 0 {
			return executar(ctx, tx, `UPDATE perguntas SET estado='aberta', volta_em=NULL WHERE id=?`, id)
		}
		return executar(ctx, tx, `UPDATE perguntas SET estado='adiada', volta_em=?, avisada_volta=0 WHERE id=?`, ate, id)
	})
	if err == nil {
		s.Mudou()
	}
	return err
}

// Pergunta como a tela do dono vê.
type Pergunta struct {
	ID        string    `json:"id"`
	Frente    int64     `json:"frente"`
	Agente    string    `json:"agente"`
	Conversa  string    `json:"conversa"`
	Versao    int       `json:"versao"`
	Urgencia  int       `json:"urgencia"`
	Estado    string    `json:"estado"`
	VoltaEm   *int64    `json:"voltaEm"`
	CriadaEm  int64     `json:"criadaEm"`
	MudouEm   int64     `json:"mudouEm"`
	Conteudo  Conteudo  `json:"conteudo"`
	OQueMudou string    `json:"oQueMudou"`
	Motivo    string    `json:"motivo,omitempty"`
	Grupo     string    `json:"grupo"` // vazio: sozinha
	Resposta  *Resposta `json:"resposta"`
	// Lida é o texto que ele tinha lido, quando a pergunta mudou depois.
	Lida       *Conteudo `json:"lida"`
	Antes      *Antes    `json:"antes"`      // resposta dada a uma versão que mudou
	JaDecidiu  *Decidida `json:"jaDecidiu"`  // o mesmo assunto, decidido antes
	Tamanhos   []Tamanho `json:"tamanhos"`   // das imagens, para reservar o lugar
	NinguemLeu bool      `json:"ninguemLeu"` // entregue há tempo e ninguém buscou
	LixeiraEm  *int64    `json:"lixeiraEm"`
	assunto    string
}

// Tamanho de uma imagem.
type Tamanho struct {
	ID      string `json:"id"`
	Largura int    `json:"largura"`
	Altura  int    `json:"altura"`
}

// Antes é a resposta que deixou de valer porque o texto mudou.
type Antes struct {
	Conteudo Conteudo `json:"conteudo"`
	Resposta Resposta `json:"resposta"`
}

// Frente como a tela vê.
type Frente struct {
	ID           int64  `json:"id"`
	Nome         string `json:"nome"`
	Icone        string `json:"icone"`
	Cor          int    `json:"cor"`
	Estado       string `json:"estado"`
	Texto        string `json:"texto"`
	Agente       string `json:"agente"`
	AtualizadaEm int64  `json:"atualizadaEm"`
	Arquivada    bool   `json:"arquivada"`
	VistoEm      *int64 `json:"vistoEm"` // último sinal da conversa que cuida dela
}

// Painel é a foto do momento.
type Painel struct {
	Agora     int64      `json:"agora"`
	Perguntas []Pergunta `json:"perguntas"`
	Frentes   []Frente   `json:"frentes"`
	// Acumular: as respostas ficam guardadas até ele mandar entregar.
	Acumular bool `json:"acumular"`
	Prontas  int  `json:"prontas"` // quantas esperam esse sinal
}

// semLeitor é quanto tempo depois da resposta o painel avisa que ninguém buscou.
const semLeitor = 10 * 60 * 1000

const campoTela = `SELECT p.id, p.frente_id, a.nome, p.conversa, p.versao, p.urgencia, CASE WHEN p.estado='adiada' AND p.volta_em<=?1 THEN 'aberta' ELSE p.estado END, p.volta_em, p.criada_em, p.mudou_em, v.conteudo, v.o_que_mudou, p.motivo, p.assunto,
	r.id, r.versao, r.tipo, r.texto, r.estado, r.criada_em, r.sai_em, r.entregue_em, r.confirmada_em, r.escolhidas, r.texto_final, r.liberada_em, p.lixeira_em
	FROM perguntas p JOIN agentes a ON a.id=p.agente_id JOIN versoes v ON v.pergunta_id=p.id AND v.versao=p.versao LEFT JOIN respostas r ON r.pergunta_id=p.id AND r.estado='valendo' `

func lerTela(l interface{ Scan(...any) error }, agora int64) (Pergunta, error) {
	var p Pergunta
	var j string
	var rid, rtipo, rtexto, restado, resc, rfinal sql.NullString
	var rversao, rcriada, rsai sql.NullInt64
	var r Resposta
	if err := l.Scan(&p.ID, &p.Frente, &p.Agente, &p.Conversa, &p.Versao, &p.Urgencia, &p.Estado, &p.VoltaEm, &p.CriadaEm, &p.MudouEm, &j, &p.OQueMudou, &p.Motivo, &p.assunto,
		&rid, &rversao, &rtipo, &rtexto, &restado, &rcriada, &rsai, &r.EntregueEm, &r.ConfirmadaEm, &resc, &rfinal, &r.LiberadaEm, &p.LixeiraEm); err != nil {
		return p, err
	}
	if err := json.Unmarshal([]byte(j), &p.Conteudo); err != nil {
		return p, fmt.Errorf("conteúdo de %s: %w", p.ID, err)
	}
	if rid.Valid {
		r.ID, r.Versao, r.Tipo, r.Texto, r.Estado, r.CriadaEm, r.SaiEm = rid.String, int(rversao.Int64), rtipo.String, rtexto.String, restado.String, rcriada.Int64, rsai.Int64
		r.TextoFinal = rfinal.String
		if err := json.Unmarshal([]byte(resc.String), &r.Escolhidas); err != nil {
			return p, err
		}
		p.Resposta = &r
		p.NinguemLeu = r.EntregueEm == nil && r.LiberadaEm != nil && agora-max(r.SaiEm, *r.LiberadaEm) > semLeitor
	}
	if p.Estado != Adiada {
		p.VoltaEm = nil
	}
	p.Tamanhos = []Tamanho{}
	return p, nil
}

// Ver monta a tela: tudo que espera alguém, e o que foi respondido há pouco ou
// ainda não chegou ao agente.
func (s *Servico) Ver(ctx context.Context) (Painel, error) {
	agora := s.agora()
	x := Painel{Agora: agora, Perguntas: []Pergunta{}, Frentes: []Frente{}}
	err := s.lendo(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `SELECT acumular FROM conta`).Scan(&x.Acumular); err != nil {
			return err
		}
		if x.Acumular {
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM respostas WHERE `+paraEntregar).Scan(&x.Prontas); err != nil {
				return err
			}
		}
		linhas, err := tx.QueryContext(ctx, campoTela+`WHERE p.lixeira_em IS NULL AND p.estado IN ('aberta','adiada','explicando') OR (p.lixeira_em IS NULL AND p.estado='respondida' AND (r.criada_em>?1-86400000 OR r.entregue_em IS NULL))
			ORDER BY p.urgencia DESC, p.criada_em, p.id LIMIT 600`, agora)
		if err != nil {
			return err
		}
		for linhas.Next() {
			p, err := lerTela(linhas, agora)
			if err != nil {
				linhas.Close()
				return err
			}
			x.Perguntas = append(x.Perguntas, p)
		}
		if err := errors.Join(linhas.Err(), linhas.Close()); err != nil {
			return err
		}
		for i := range x.Perguntas {
			if err := completar(ctx, tx, &x.Perguntas[i]); err != nil {
				return err
			}
		}
		agrupar(x.Perguntas)
		fr, err := tx.QueryContext(ctx, `SELECT f.id, f.nome, f.icone, f.cor, f.estado, f.texto, coalesce(a.nome,''), f.atualizada_em, f.arquivada_em IS NOT NULL,
			(SELECT max(c.visto_em) FROM conversas c WHERE c.agente_id=f.agente_id AND c.nome=f.conversa)
			FROM frentes f LEFT JOIN agentes a ON a.id=f.agente_id ORDER BY f.atualizada_em DESC, f.id`)
		if err != nil {
			return err
		}
		defer fr.Close()
		for fr.Next() {
			var f Frente
			if err := fr.Scan(&f.ID, &f.Nome, &f.Icone, &f.Cor, &f.Estado, &f.Texto, &f.Agente, &f.AtualizadaEm, &f.Arquivada, &f.VistoEm); err != nil {
				return err
			}
			x.Frentes = append(x.Frentes, f)
		}
		return fr.Err()
	})
	return x, err
}

// lendo roda tudo na mesma foto do banco.
func (s *Servico) lendo(ctx context.Context, f func(*sql.Tx) error) error {
	tx, err := s.b.Leitura.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // só leitura
	return f(tx)
}

func completar(ctx context.Context, tx *sql.Tx, p *Pergunta) error {
	if len(p.Conteudo.Imagens) > 0 {
		b, _ := json.Marshal(p.Conteudo.Imagens)
		linhas, err := tx.QueryContext(ctx, `SELECT i.id, i.largura, i.altura FROM json_each(?) j JOIN imagens i ON i.id=j.value ORDER BY j.key`, string(b))
		if err != nil {
			return err
		}
		defer linhas.Close()
		for linhas.Next() {
			var t Tamanho
			if err := linhas.Scan(&t.ID, &t.Largura, &t.Altura); err != nil {
				return err
			}
			p.Tamanhos = append(p.Tamanhos, t)
		}
		if err := linhas.Err(); err != nil {
			return err
		}
	}
	if p.Estado == Respondida || p.Estado == Retirada {
		return nil
	}
	if p.Versao > 1 {
		var lida string
		err := tx.QueryRowContext(ctx, `SELECT v.conteudo FROM perguntas p JOIN versoes v ON v.pergunta_id=p.id AND v.versao=p.lida_versao WHERE p.id=? AND p.lida_versao<p.versao`, p.ID).Scan(&lida)
		if err == nil {
			err = json.Unmarshal([]byte(lida), &p.Lida)
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	if p.Versao > 1 {
		var a Antes
		var j, esc string
		err := tx.QueryRowContext(ctx, `SELECT r.id, r.versao, r.tipo, r.texto, r.estado, r.criada_em, r.sai_em, v.conteudo, r.escolhidas, r.texto_final FROM respostas r JOIN versoes v ON v.pergunta_id=r.pergunta_id AND v.versao=r.versao
			WHERE r.pergunta_id=? AND r.estado IN ('vencida','encerrada') ORDER BY r.criada_em DESC, r.versao DESC LIMIT 1`, p.ID).Scan(&a.Resposta.ID, &a.Resposta.Versao, &a.Resposta.Tipo, &a.Resposta.Texto, &a.Resposta.Estado, &a.Resposta.CriadaEm, &a.Resposta.SaiEm, &j, &esc, &a.Resposta.TextoFinal)
		if err == nil {
			if err := json.Unmarshal([]byte(esc), &a.Resposta.Escolhidas); err != nil {
				return err
			}
			if err := json.Unmarshal([]byte(j), &a.Conteudo); err != nil {
				return err
			}
			p.Antes = &a
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	var d Decidida
	var escolhidas string
	err := tx.QueryRowContext(ctx, `SELECT q.id, v.conteudo->>'titulo', r.tipo, r.texto, r.criada_em, coalesce(v.conteudo->>'sem_volta',''), a.nome, r.escolhidas FROM perguntas q JOIN agentes a ON a.id=q.agente_id JOIN respostas r ON r.pergunta_id=q.id AND r.estado='valendo' JOIN versoes v ON v.pergunta_id=r.pergunta_id AND v.versao=r.versao
		WHERE q.frente_id=? AND q.assunto=? AND q.id<>? AND q.estado='respondida' AND q.lixeira_em IS NULL AND r.tipo NOT IN ('explica','dispensa') ORDER BY r.criada_em DESC LIMIT 1`, p.Frente, p.assunto, p.ID).Scan(&d.Pergunta, &d.Titulo, &d.Decisao, &d.Palavras, &d.DecididaE, &d.SemVolta, &d.Agente, &escolhidas)
	if err == nil {
		err = json.Unmarshal([]byte(escolhidas), &d.Escolhidas)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	p.JaDecidiu = &d
	return err
}

// agrupar junta as que esperam o dono e falam do mesmo assunto.
func agrupar(ps []Pergunta) {
	var vivas []int
	for i, p := range ps {
		if p.Estado == Aberta || p.Estado == Adiada {
			vivas = append(vivas, i)
		}
	}
	pai := map[int]int{}
	var raizDe func(int) int
	raizDe = func(i int) int {
		if p, ok := pai[i]; ok && p != i {
			pai[i] = raizDe(p)
			return pai[i]
		}
		return i
	}
	titulos := map[int]map[string]bool{}
	for _, i := range vivas {
		titulos[i] = palavras(ps[i].Conteudo.Titulo)
	}
	for a, i := range vivas {
		for _, j := range vivas[a+1:] {
			mesmo := ps[i].assunto == ps[j].assunto || (ps[i].Frente == ps[j].Frente && parecidos(titulos[i], titulos[j]))
			if mesmo && raizDe(i) != raizDe(j) {
				pai[raizDe(j)] = raizDe(i)
			}
		}
	}
	quantas := map[int]int{}
	for _, i := range vivas {
		quantas[raizDe(i)]++
	}
	for _, i := range vivas {
		if r := raizDe(i); quantas[r] > 1 {
			ps[i].Grupo = ps[r].ID
		}
	}
}

// Passo é uma resposta que já foi dada a uma pergunta, com o texto que ele leu.
type Passo struct {
	Conteudo Conteudo `json:"conteudo"`
	Resposta Resposta `json:"resposta"`
}

// Detalhe é a pergunta inteira, com tudo que já foi respondido nela.
type Detalhe struct {
	Pergunta Pergunta `json:"pergunta"`
	Trilha   []Passo  `json:"trilha"` // da mais nova para a mais antiga
}

// VerPergunta abre qualquer pergunta, inclusive as antigas e as da lixeira.
func (s *Servico) VerPergunta(ctx context.Context, id string) (Detalhe, error) {
	d := Detalhe{Trilha: []Passo{}}
	agora := s.agora()
	return d, s.lendo(ctx, func(tx *sql.Tx) error {
		var err error
		d.Pergunta, err = lerTela(tx.QueryRowContext(ctx, campoTela+`WHERE p.id=?2`, agora, id), agora)
		if errors.Is(err, sql.ErrNoRows) {
			return contas.ErrNaoAchei
		}
		if err != nil {
			return err
		}
		if err := completar(ctx, tx, &d.Pergunta); err != nil {
			return err
		}
		linhas, err := tx.QueryContext(ctx, `SELECT v.conteudo, r.id, r.versao, r.tipo, r.texto, r.escolhidas, r.texto_final, r.estado, r.criada_em, r.sai_em, r.liberada_em, r.entregue_em, r.confirmada_em
			FROM respostas r JOIN versoes v ON v.pergunta_id=r.pergunta_id AND v.versao=r.versao WHERE r.pergunta_id=? AND r.estado<>'desfeita' ORDER BY r.criada_em DESC, r.rowid DESC LIMIT 200`, id)
		if err != nil {
			return err
		}
		defer linhas.Close()
		for linhas.Next() {
			var x Passo
			var c, e string
			r := &x.Resposta
			if err := linhas.Scan(&c, &r.ID, &r.Versao, &r.Tipo, &r.Texto, &e, &r.TextoFinal, &r.Estado, &r.CriadaEm, &r.SaiEm, &r.LiberadaEm, &r.EntregueEm, &r.ConfirmadaEm); err != nil {
				return err
			}
			if err := errors.Join(json.Unmarshal([]byte(c), &x.Conteudo), json.Unmarshal([]byte(e), &r.Escolhidas)); err != nil {
				return err
			}
			d.Trilha = append(d.Trilha, x)
		}
		return linhas.Err()
	})
}

// FiltroHistorico do que já foi decidido.
type FiltroHistorico struct {
	Busca  string
	Tipo   string // sim, nao, escolha, texto, explica, dispensa ou vazio
	Frente int64
	Antes  int64 // para a página seguinte
	// Lixeira mostra só o que ele jogou fora.
	Lixeira bool
}

// Historico é a lista de decisões: uma linha por pergunta, com a resposta que
// está valendo.
type Historico struct {
	Itens []Pergunta `json:"itens"`
	Mais  bool       `json:"mais"`
	// Quantas há de cada tipo, com a mesma busca e a mesma frente.
	Contas map[string]int `json:"contas"`
}

// Decididas monta o histórico.
func (s *Servico) Decididas(ctx context.Context, f FiltroHistorico) (Historico, error) {
	h := Historico{Itens: []Pergunta{}, Contas: map[string]int{"todas": 0, "lixeira": 0}}
	if f.Antes == 0 {
		f.Antes = 1 << 62
	}
	quero := palavras(f.Busca)
	const pagina = 40
	agora := s.agora()
	nomes := map[int64]string{}
	err := s.lendo(ctx, func(tx *sql.Tx) error {
		fr, err := tx.QueryContext(ctx, `SELECT id, nome FROM frentes`)
		if err != nil {
			return err
		}
		for fr.Next() {
			var id int64
			var nome string
			if err := fr.Scan(&id, &nome); err != nil {
				fr.Close()
				return err
			}
			nomes[id] = nome
		}
		if err := errors.Join(fr.Err(), fr.Close()); err != nil {
			return err
		}
		linhas, err := tx.QueryContext(ctx, campoTela+`WHERE r.id IS NOT NULL AND (?2=0 OR p.frente_id=?2) ORDER BY r.criada_em DESC, p.id LIMIT 5000`, agora, f.Frente)
		if err != nil {
			return err
		}
		defer linhas.Close()
		for linhas.Next() {
			p, err := lerTela(linhas, agora)
			if err != nil {
				return err
			}
			r := p.Resposta
			if len(quero) > 0 && !contemTodas(strings.Join([]string{p.Conteudo.Titulo, p.Conteudo.Contexto, p.Conteudo.Decisao, r.Texto, r.TextoFinal, strings.Join(r.Escolhidas, " "), nomes[p.Frente], p.Agente}, " "), quero) {
				continue
			}
			if p.LixeiraEm != nil {
				h.Contas["lixeira"]++
			} else {
				h.Contas["todas"]++
				h.Contas[r.Tipo]++
			}
			if (p.LixeiraEm != nil) != f.Lixeira || f.Tipo != "" && f.Tipo != r.Tipo || r.CriadaEm >= f.Antes {
				continue
			}
			if len(h.Itens) == pagina {
				h.Mais = true
				continue
			}
			h.Itens = append(h.Itens, p)
		}
		return linhas.Err()
	})
	return h, err
}

const paraEntregar = `estado='valendo' AND liberada_em IS NULL AND entregue_em IS NULL AND pergunta_id IN (SELECT id FROM perguntas WHERE lixeira_em IS NULL)`

// Entregar libera as respostas acumuladas para quem está esperando. Sem ids,
// libera todas.
func (s *Servico) Entregar(ctx context.Context, perguntas []string) (int64, error) {
	r, err := s.b.Escrita.ExecContext(ctx, `UPDATE respostas SET liberada_em=?1 WHERE `+paraEntregar+` AND (json_array_length(?2)=0 OR pergunta_id IN (SELECT value FROM json_each(?2)))`, s.agora(), listaJSON(perguntas))
	if err != nil {
		return 0, err
	}
	n, err := r.RowsAffected()
	s.Mudou()
	return n, err
}

// Lixeira guarda ou devolve uma decisão. A resposta que ainda não saiu não sai.
func (s *Servico) Lixeira(ctx context.Context, id string, por bool) error {
	err := s.b.Transacao(ctx, func(tx *sql.Tx) error {
		p, err := lerPergunta(tx.QueryRowContext(ctx, `SELECT `+camposPergunta+` FROM perguntas WHERE id=?`, id))
		if err != nil {
			return err
		}
		if por && p.estado != Respondida && p.estado != Retirada {
			return contas.Recusa("", "Essa ainda espera resposta. Dispense a pergunta em vez de jogar fora.")
		}
		var quando any
		if por {
			quando = s.agora()
		}
		return executar(ctx, tx, `UPDATE perguntas SET lixeira_em=? WHERE id=?`, quando, id)
	})
	if err == nil {
		s.Mudou()
	}
	return err
}

// Organizar muda a urgência ou a frente de uma pergunta. O texto é do agente.
func (s *Servico) Organizar(ctx context.Context, id string, urgencia int, frente int64) error {
	if urgencia < 0 || urgencia > 3 {
		return contas.Recusa("urgencia", "Urgência desconhecida.")
	}
	r, err := s.b.Escrita.ExecContext(ctx, `UPDATE perguntas SET urgencia=CASE WHEN ?1>0 THEN ?1 ELSE urgencia END, frente_id=CASE WHEN ?2>0 THEN ?2 ELSE frente_id END WHERE id=?3 AND (?2=0 OR EXISTS(SELECT 1 FROM frentes WHERE id=?2))`, urgencia, frente, id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return contas.ErrNaoAchei
	}
	s.Mudou()
	return nil
}

// MudarFrente troca nome, ícone e cor. O agente pode seguir usando o nome antigo.
func (s *Servico) MudarFrente(ctx context.Context, id int64, nome, icone string, cor int) error {
	nome = limpar(nome, false)
	chave := normalizar(nome)
	if chave == "" || utf8.RuneCountInString(nome) > 60 {
		return contas.Recusa("nome", "Dê um nome de até 60 letras.")
	}
	if cor < 0 || cor > 7 || !slices.ContainsFunc(Icones, func(i Icone) bool { return i.Nome == icone }) {
		return contas.Recusa("icone", "Escolha um ícone e uma cor da lista.")
	}
	err := s.b.Transacao(ctx, func(tx *sql.Tx) error {
		var dona int64
		err := tx.QueryRowContext(ctx, `SELECT frente_id FROM frente_nomes WHERE chave=?`, chave).Scan(&dona)
		if err == nil && dona != id {
			return contas.Recusa("nome", "Já existe uma frente com esse nome.")
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		r, err := tx.ExecContext(ctx, `UPDATE frentes SET nome=?, icone=?, cor=? WHERE id=?`, nome, icone, cor, id)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n == 0 {
			return contas.ErrNaoAchei
		}
		return executar(ctx, tx, `INSERT INTO frente_nomes (chave, frente_id) VALUES (?,?) ON CONFLICT DO NOTHING`, chave, id)
	})
	if err == nil {
		s.Mudou()
	}
	return err
}

// ArquivarFrente some com a frente da visão geral. Volta sozinha se um agente
// falar dela.
func (s *Servico) ArquivarFrente(ctx context.Context, id int64, por bool) error {
	if !por {
		_, err := s.b.Escrita.ExecContext(ctx, `UPDATE frentes SET arquivada_em=NULL WHERE id=?`, id)
		s.Mudou()
		return err
	}
	var esperando int
	if err := s.b.Leitura.QueryRowContext(ctx, `SELECT count(*) FROM perguntas WHERE frente_id=? AND estado IN ('aberta','adiada','explicando')`, id).Scan(&esperando); err != nil {
		return err
	}
	if esperando > 0 {
		return contas.Recusa("", "Essa frente ainda tem pergunta esperando você.")
	}
	r, err := s.b.Escrita.ExecContext(ctx, `UPDATE frentes SET arquivada_em=? WHERE id=?`, s.agora(), id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return contas.ErrNaoAchei
	}
	s.Mudou()
	return nil
}

// Voltaram marca as adiadas que venceram e devolve quais são, uma vez cada.
func (s *Servico) Voltaram(ctx context.Context) ([]Chegada, error) {
	agora := s.agora()
	var tem bool
	if err := s.b.Leitura.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM perguntas WHERE estado='adiada' AND volta_em<=?)`, agora).Scan(&tem); err != nil || !tem {
		return nil, err
	}
	var saida []Chegada
	err := s.b.Transacao(ctx, func(tx *sql.Tx) error {
		linhas, err := tx.QueryContext(ctx, `SELECT p.id, v.conteudo->>'titulo', f.nome, p.urgencia=3 FROM perguntas p JOIN frentes f ON f.id=p.frente_id JOIN versoes v ON v.pergunta_id=p.id AND v.versao=p.versao WHERE p.estado='adiada' AND p.volta_em<=?`, agora)
		if err != nil {
			return err
		}
		for linhas.Next() {
			var c Chegada
			if err := linhas.Scan(&c.ID, &c.Titulo, &c.Frente, &c.Urgente); err != nil {
				linhas.Close()
				return err
			}
			saida = append(saida, c)
		}
		if err := errors.Join(linhas.Err(), linhas.Close()); err != nil {
			return err
		}
		return executar(ctx, tx, `UPDATE perguntas SET estado='aberta', volta_em=NULL, avisada_volta=1 WHERE estado='adiada' AND volta_em<=?`, agora)
	})
	if err == nil && len(saida) > 0 {
		s.Mudou()
	}
	return saida, err
}
