package decisoes

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/flavio-cesar/aval/interno/contas"
)

// Icone de uma frente.
type Icone struct {
	Nome     string
	Palavras []string
}

// Icones que uma frente pode ter, com as palavras que o escolhem sozinho.
var Icones = []Icone{
	{"video", []string{"video", "videos", "reels", "short", "shorts", "youtube", "canal", "filme", "curtos", "gravacao", "gravar"}},
	{"som", []string{"podcast", "audio", "musica", "voz", "episodio", "radio"}},
	{"cubo", []string{"3d", "kit", "blender", "modelo"}},
	{"loja", []string{"loja", "checkout", "venda", "vendas", "pack", "produto", "kiwify", "oferta"}},
	{"dinheiro", []string{"pagamento", "preco", "financeiro", "custo", "imposto", "anuncio", "anuncios"}},
	{"conversa", []string{"cliente", "mensagem", "whatsapp", "atendimento", "conversa", "email", "suporte"}},
	{"texto", []string{"blog", "texto", "post", "posts", "roteiro", "artigo", "livro"}},
	{"globo", []string{"site", "pagina", "landing", "seo", "dominio"}},
	{"codigo", []string{"codigo", "api", "github", "open", "biblioteca", "pr", "app", "sistema"}},
	{"servidor", []string{"servidor", "vps", "deploy", "banco", "backup"}},
	{"escudo", []string{"seguranca", "login", "senha", "auditoria"}},
	{"raio", []string{"automacao", "automacoes", "robo", "agente", "agentes", "spark"}},
	{"estudo", []string{"aula", "curso", "estudo", "concurso", "prova", "guia"}},
	{"pasta", nil},
}

func escolherIcone(pedido, nome string) string {
	pedido = normalizar(pedido)
	tem := palavras(nome)
	for _, i := range Icones {
		if i.Nome == pedido {
			return i.Nome
		}
	}
	for _, i := range Icones {
		for _, p := range i.Palavras {
			if tem[p] {
				return i.Nome
			}
		}
	}
	return "pasta"
}

type linhaFrente struct {
	id   int64
	nome string
}

// frente acha pelo nome, sem ligar para acento e maiúscula, ou cria.
func (s *Servico) frente(ctx context.Context, tx *sql.Tx, agente int64, nome, icone string, agora int64) (f linhaFrente, err error) {
	nome = limpar(nome, false)
	chave := normalizar(nome)
	if n := utf8.RuneCountInString(nome); chave == "" || n > 60 || alfabetosMisturados(nome) {
		return f, contas.Recusa("frente", "Diga a frente: o nome do projeto, com até 60 letras.")
	}
	err = tx.QueryRowContext(ctx, `SELECT f.id, f.nome FROM frente_nomes n JOIN frentes f ON f.id=n.frente_id WHERE n.chave=?`, chave).Scan(&f.id, &f.nome)
	if err == nil {
		return f, executar(ctx, tx, `UPDATE frentes SET arquivada_em=NULL WHERE id=? AND arquivada_em IS NOT NULL`, f.id)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return f, err
	}
	var quantas, minhas int
	if err := tx.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE criada_por=? AND arquivada_em IS NULL) FROM frentes`, agente).Scan(&quantas, &minhas); err != nil {
		return f, err
	}
	if minhas >= maxFrentes {
		return f, contas.Recusa("frente", "Este agente já criou frentes demais. Use uma das que já estão no painel.")
	}
	f.nome = nome
	err = tx.QueryRowContext(ctx, `INSERT INTO frentes (nome, chave, icone, cor, criada_por, atualizada_em) VALUES (?,?,?,?,?,?) RETURNING id`, nome, chave, escolherIcone(icone, nome), quantas%8, agente, agora).Scan(&f.id)
	if err != nil {
		return f, err
	}
	return f, executar(ctx, tx, `INSERT INTO frente_nomes (chave, frente_id) VALUES (?,?)`, chave, f.id)
}

// Andamento diz como vai uma frente.
type Andamento struct {
	Frente   string `json:"frente"`
	Estado   string `json:"estado"`
	Texto    string `json:"texto"`
	Icone    string `json:"icone,omitempty"`
	Conversa string `json:"conversa,omitempty"`
}

// Andar registra o andamento contado pelo agente.
func (s *Servico) Andar(ctx context.Context, ag contas.Agente, a Andamento) error {
	conversa, err := lerConversa(a.Conversa)
	if err != nil {
		return err
	}
	a.Estado = strings.ToLower(strings.TrimSpace(a.Estado))
	if a.Estado != "rodando" && a.Estado != "pronto" && a.Estado != "parado" {
		return contas.Recusa("estado", "estado aceita rodando, pronto ou parado.")
	}
	a.Texto = limpar(a.Texto, false)
	if n := utf8.RuneCountInString(a.Texto); n < 1 || n > 200 {
		return contas.Recusa("texto", "Conte em uma frase o que está acontecendo, com até 200 letras.")
	}
	if segredos.MatchString(a.Texto) {
		return contas.Recusa("texto", "Tem uma chave ou senha nesse texto. Tire e mande de novo.")
	}
	agora := s.agora()
	err = s.b.Transacao(ctx, func(tx *sql.Tx) error {
		if err := s.visto(ctx, tx, ag.ID, conversa, agora); err != nil {
			return err
		}
		f, err := s.frente(ctx, tx, ag.ID, a.Frente, a.Icone, agora)
		if err != nil {
			return err
		}
		return executar(ctx, tx, `UPDATE frentes SET estado=?, texto=?, agente_id=?, conversa=?, atualizada_em=? WHERE id=?`, a.Estado, a.Texto, ag.ID, conversa, agora, f.id)
	})
	if err == nil {
		s.Mudou()
	}
	return err
}

// Assumir passa para esta conversa as perguntas de uma frente cuja conversa
// morreu. Só vale entre conversas da mesma chave.
func (s *Servico) Assumir(ctx context.Context, ag contas.Agente, frente, conversa string) (int64, error) {
	conversa, err := lerConversa(conversa)
	if err != nil {
		return 0, err
	}
	var n int64
	agora := s.agora()
	err = s.b.Transacao(ctx, func(tx *sql.Tx) error {
		if err := s.visto(ctx, tx, ag.ID, conversa, agora); err != nil {
			return err
		}
		r, err := tx.ExecContext(ctx, `UPDATE perguntas SET conversa=?1 WHERE agente_id=?2 AND conversa<>?1 AND frente_id=(SELECT frente_id FROM frente_nomes WHERE chave=?3)
			AND (estado IN ('aberta','adiada','explicando') OR (estado='respondida' AND EXISTS(SELECT 1 FROM respostas r WHERE r.pergunta_id=perguntas.id AND r.estado='valendo' AND r.confirmada_em IS NULL)))`, conversa, ag.ID, normalizar(frente))
		if err != nil {
			return err
		}
		n, err = r.RowsAffected()
		return err
	})
	if err == nil {
		s.Mudou()
	}
	return n, err
}

// GuardarImagem recebe uma imagem já conferida pelo servidor.
func (s *Servico) GuardarImagem(ctx context.Context, ag contas.Agente, tipo string, largura, altura int, dados []byte) (string, error) {
	agora := s.agora()
	id := sortearID("i-")
	err := s.b.Transacao(ctx, func(tx *sql.Tx) error {
		// Imagem enviada e nunca usada não fica ocupando espaço.
		if err := executar(ctx, tx, `DELETE FROM imagens WHERE pergunta_id IS NULL AND criada_em<?`, agora-24*3600*1000); err != nil {
			return err
		}
		var soltas, total int64
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE pergunta_id IS NULL), coalesce(sum(length(dados)) FILTER (WHERE criada_em>?),0) FROM imagens WHERE agente_id=?`, agora-30*24*3600*1000, ag.ID).Scan(&soltas, &total); err != nil {
			return err
		}
		if soltas >= 40 || total > 500<<20 {
			return contas.Recusa("", "Este agente já mandou imagens demais nos últimos 30 dias.")
		}
		return executar(ctx, tx, `INSERT INTO imagens (id, agente_id, tipo, largura, altura, dados, criada_em) VALUES (?,?,?,?,?,?,?)`, id, ag.ID, tipo, largura, altura, dados, agora)
	})
	return id, err
}

// Imagem para a tela do dono.
func (s *Servico) Imagem(ctx context.Context, id string) (tipo string, dados []byte, err error) {
	err = s.b.Leitura.QueryRowContext(ctx, `SELECT tipo, dados FROM imagens WHERE id=?`, id).Scan(&tipo, &dados)
	if errors.Is(err, sql.ErrNoRows) {
		err = contas.ErrNaoAchei
	}
	return
}
