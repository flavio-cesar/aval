// Package contas cuida do dono do painel, das sessões dele e das chaves dos
// agentes. São dois mundos: a sessão responde, a chave de agente só pergunta.
package contas

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"

	"github.com/flavio-cesar/aval/interno/banco"
)

// Erro é uma recusa que a pessoa (ou o agente) pode entender e resolver.
type Erro struct {
	Campo string
	Texto string
}

func (e *Erro) Error() string { return e.Texto }

// Recusa monta um Erro.
func Recusa(campo, texto string) error { return &Erro{Campo: campo, Texto: texto} }

var (
	// ErrSemSessao pede login.
	ErrSemSessao = errors.New("sessão ausente, vencida ou encerrada")
	// ErrNaoAchei serve para o que não existe e para o que não é de quem pede.
	ErrNaoAchei = errors.New("não encontrado")
	// ErrNomeEmUso é a segunda conexão com o mesmo nome.
	ErrNomeEmUso = Recusa("nome", "Já existe uma conexão com esse nome.")
)

const diasDeSessao = 60

// Usuario é o dono do painel.
type Usuario struct {
	ID    int64  `json:"-"`
	Nome  string `json:"nome"`
	Email string `json:"email"`
}

// Contas guarda as operações de acesso.
type Contas struct {
	b     *banco.Banco
	vagas chan struct{}
	falso string
}

// Novo prepara o serviço.
func Novo(b *banco.Banco) *Contas {
	c := &Contas{b: b, vagas: make(chan struct{}, 2)}
	c.falso = c.gerarHash("senha que ninguém usa")
	return c
}

func (c *Contas) derivar(senha string, sal []byte) []byte {
	c.vagas <- struct{}{} // cada conta usa 19 MB; no máximo duas ao mesmo tempo
	defer func() { <-c.vagas }()
	return argon2.IDKey([]byte(senha), sal, 2, 19*1024, 1, 32)
}

func (c *Contas) gerarHash(senha string) string {
	sal := make([]byte, 16)
	rand.Read(sal)
	b64 := base64.RawStdEncoding.EncodeToString
	return "argon2id$" + b64(sal) + "$" + b64(c.derivar(senha, sal))
}

func (c *Contas) confereHash(senha, guardado string) bool {
	p := strings.Split(guardado, "$")
	if len(p) != 3 || p[0] != "argon2id" {
		return false
	}
	sal, e1 := base64.RawStdEncoding.DecodeString(p[1])
	esperado, e2 := base64.RawStdEncoding.DecodeString(p[2])
	if e1 != nil || e2 != nil {
		return false
	}
	return subtle.ConstantTimeCompare(c.derivar(senha, sal), esperado) == 1
}

func validarSenha(senha string) error {
	switch n := utf8.RuneCountInString(senha); {
	case n < 8:
		return Recusa("senha", "Use pelo menos 8 caracteres.")
	case len(senha) > 200:
		return Recusa("senha", "Essa senha passou de 200 caracteres.")
	}
	facil := strings.ToLower(senha)
	for _, x := range []string{"0123456789012345678901234567890", "9876543210987654321098765432109", "qwertyuiopasdfghjklzxcvbnm", "abcdefghijklmnopqrstuvwxyz", "password123", "senha12345678", "senha123", "admin12345"} {
		if strings.Contains(x, facil) || strings.Trim(facil, facil[:1]) == "" {
			return Recusa("senha", "Essa senha é das primeiras que alguém tenta. Junte três palavras, por exemplo.")
		}
	}
	return nil
}

func validarNome(nome string) (string, error) {
	nome = strings.Join(strings.Fields(nome), " ")
	if n := utf8.RuneCountInString(nome); n < 1 || n > 80 {
		return "", Recusa("nome", "Escreva seu nome.")
	}
	return nome, nil
}

func validarEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	a, err := mail.ParseAddress(email)
	if err != nil || a.Address != email || len(email) > 200 || !strings.Contains(email[strings.LastIndex(email, "@")+1:], ".") {
		return "", Recusa("email", "Confira o e-mail. Exemplo: nome@site.com")
	}
	return email, nil
}

// TemDono diz se o painel já foi configurado.
func (c *Contas) TemDono(ctx context.Context) (tem bool, err error) {
	err = c.b.Leitura.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM usuarios)`).Scan(&tem)
	return
}

// Comecar cria o dono. Só funciona uma vez.
func (c *Contas) Comecar(ctx context.Context, nome, email, senha string) (Usuario, error) {
	nome, err := validarNome(nome)
	if err != nil {
		return Usuario{}, err
	}
	if email, err = validarEmail(email); err != nil {
		return Usuario{}, err
	}
	if err := validarSenha(senha); err != nil {
		return Usuario{}, err
	}
	hash, agora := c.gerarHash(senha), time.Now().UnixMilli()
	err = c.b.Transacao(ctx, func(tx *sql.Tx) error {
		r, err := tx.ExecContext(ctx, `INSERT INTO conta (id, criada_em) VALUES (1, ?) ON CONFLICT DO NOTHING`, agora)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n == 0 {
			return Recusa("", "Este painel já tem dono. Entre com a sua conta.")
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO usuarios (id, nome, email, senha_hash, criado_em) VALUES (1,?,?,?,?)`, nome, email, hash, agora)
		return err
	})
	return Usuario{ID: 1, Nome: nome, Email: email}, err
}

// Entrar confere e-mail e senha. O tempo de resposta é parecido quando o
// e-mail não existe, para não revelar quem tem conta.
func (c *Contas) Entrar(ctx context.Context, email, senha string) (Usuario, error) {
	naoConfere := Recusa("senha", "E-mail ou senha não conferem.")
	if len(senha) > 200 || len(email) > 200 {
		return Usuario{}, naoConfere
	}
	var u Usuario
	var hash string
	err := c.b.Leitura.QueryRowContext(ctx, `SELECT id, nome, email, senha_hash FROM usuarios WHERE email = ?`, strings.TrimSpace(email)).Scan(&u.ID, &u.Nome, &u.Email, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		c.confereHash(senha, c.falso)
		return Usuario{}, naoConfere
	}
	if err != nil {
		return Usuario{}, err
	}
	if !c.confereHash(senha, hash) {
		return Usuario{}, naoConfere
	}
	return u, nil
}

func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

func sortear() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// HashDaSessao identifica a sessão no banco sem guardar o token.
func HashDaSessao(token string) []byte { return hashToken(token) }

// AbrirSessao cria a sessão e devolve o token do cookie e o selo, que o
// navegador guarda à parte.
func (c *Contas) AbrirSessao(ctx context.Context, usuario int64, aparelho string) (string, string, time.Time, error) {
	token, selo, agora := sortear(), sortear(), time.Now()
	expira := agora.AddDate(0, 0, diasDeSessao)
	if len(aparelho) > 200 {
		aparelho = aparelho[:200]
	}
	err := c.b.Transacao(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessoes WHERE expira_em < ?`, agora.UnixMilli()); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO sessoes (hash, selo_hash, usuario_id, aparelho, criada_em, usada_em, expira_em) VALUES (?,?,?,?,?,?,?)`,
			hashToken(token), hashToken(selo), usuario, strings.ToValidUTF8(aparelho, ""), agora.UnixMilli(), agora.UnixMilli(), expira.UnixMilli())
		return err
	})
	return token, selo, expira, err
}

// Quem devolve o dono da sessão, lido do banco a cada pedido. Exige o cookie e
// o selo.
func (c *Contas) Quem(ctx context.Context, token, selo string) (Usuario, error) {
	if selo == "" {
		return Usuario{}, ErrSemSessao
	}
	return c.quem(ctx, token, hashToken(selo))
}

// Aberta só diz se a sessão existe, para escolher entre cookies repetidos. Não
// autoriza nada.
func (c *Contas) Aberta(ctx context.Context, token string) error {
	_, err := c.quem(ctx, token, nil)
	return err
}

func (c *Contas) quem(ctx context.Context, token string, selo []byte) (Usuario, error) {
	if token == "" {
		return Usuario{}, ErrSemSessao
	}
	var u Usuario
	var usada int64
	agora, hash := time.Now(), hashToken(token)
	err := c.b.Leitura.QueryRowContext(ctx, `SELECT u.id, u.nome, u.email, s.usada_em FROM sessoes s JOIN usuarios u ON u.id = s.usuario_id WHERE s.hash = ? AND s.expira_em > ? AND (? IS NULL OR s.selo_hash = ?)`,
		hash, agora.UnixMilli(), selo, selo).Scan(&u.ID, &u.Nome, &u.Email, &usada)
	if errors.Is(err, sql.ErrNoRows) {
		return Usuario{}, ErrSemSessao
	}
	if err != nil {
		return Usuario{}, err
	}
	if agora.UnixMilli()-usada > time.Hour.Milliseconds() {
		_, err = c.b.Escrita.ExecContext(ctx, `UPDATE sessoes SET usada_em = ?, expira_em = ? WHERE hash = ?`, agora.UnixMilli(), agora.AddDate(0, 0, diasDeSessao).UnixMilli(), hash)
	}
	return u, err
}

// Sair encerra a sessão. O aparelho ligado a ela para de receber notificações.
func (c *Contas) Sair(ctx context.Context, token string) error {
	_, err := c.b.Escrita.ExecContext(ctx, `DELETE FROM sessoes WHERE hash = ?`, hashToken(token))
	return err
}

// SessaoAberta é um aparelho conectado.
type SessaoAberta struct {
	ID       string `json:"id"`
	Aparelho string `json:"aparelho"`
	UsadaEm  int64  `json:"usadaEm"`
	Atual    bool   `json:"atual"`
}

// Sessoes lista os aparelhos conectados.
func (c *Contas) Sessoes(ctx context.Context, atual string) ([]SessaoAberta, error) {
	linhas, err := c.b.Leitura.QueryContext(ctx, `SELECT hash, aparelho, usada_em FROM sessoes WHERE expira_em > ? ORDER BY usada_em DESC`, time.Now().UnixMilli())
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	minha := base64.RawURLEncoding.EncodeToString(hashToken(atual))
	saida := []SessaoAberta{}
	for linhas.Next() {
		var h []byte
		var s SessaoAberta
		if err := linhas.Scan(&h, &s.Aparelho, &s.UsadaEm); err != nil {
			return nil, err
		}
		s.ID = base64.RawURLEncoding.EncodeToString(h)
		s.Atual = s.ID == minha
		saida = append(saida, s)
	}
	return saida, linhas.Err()
}

// EncerrarSessao desconecta um aparelho.
func (c *Contas) EncerrarSessao(ctx context.Context, id string) error {
	h, err := base64.RawURLEncoding.DecodeString(id)
	if err != nil {
		return ErrNaoAchei
	}
	return umaLinha(c.b.Escrita.ExecContext(ctx, `DELETE FROM sessoes WHERE hash = ?`, h))
}

func umaLinha(r sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrNaoAchei
	}
	return nil
}

// TrocarSenha exige a senha atual e desconecta os outros aparelhos.
func (c *Contas) TrocarSenha(ctx context.Context, atual, nova, token string) error {
	var hash string
	if err := c.b.Leitura.QueryRowContext(ctx, `SELECT senha_hash FROM usuarios`).Scan(&hash); err != nil {
		return err
	}
	if len(atual) > 200 || !c.confereHash(atual, hash) {
		return Recusa("atual", "A senha atual não confere.")
	}
	return c.gravarSenha(ctx, nova, hashToken(token))
}

// RedefinirSenha troca a senha sem pedir a antiga. Só o comando do servidor usa.
func (c *Contas) RedefinirSenha(ctx context.Context, nova string) error {
	if tem, err := c.TemDono(ctx); err != nil || !tem {
		return errors.Join(err, ErrNaoAchei)
	}
	return c.gravarSenha(ctx, nova, []byte{})
}

func (c *Contas) gravarSenha(ctx context.Context, nova string, manter []byte) error {
	if err := validarSenha(nova); err != nil {
		return err
	}
	hash := c.gerarHash(nova)
	return c.b.Transacao(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE usuarios SET senha_hash = ?`, hash); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM sessoes WHERE hash <> ?`, manter)
		return err
	})
}

// ---- agentes ----

// PrefixoChave marca a chave de agente, para ferramentas que procuram segredo
// vazado acharem fácil.
const PrefixoChave = "agente_"

// Agente é um programa que pode perguntar.
type Agente struct {
	ID       int64  `json:"id"`
	Nome     string `json:"nome"`
	Programa string `json:"programa"` // claude, codex ou outro
	CriadoEm int64  `json:"criadoEm"`
	VistoEm  *int64 `json:"vistoEm"`
}

// CriarAgente devolve a chave uma vez só. No banco fica o resumo dela.
func (c *Contas) CriarAgente(ctx context.Context, nome, programa string) (Agente, string, error) {
	nome = strings.Join(strings.Fields(nome), " ")
	if n := utf8.RuneCountInString(nome); n < 1 || n > 40 {
		return Agente{}, "", Recusa("nome", "Dê um nome de até 40 letras. Exemplo: Claude Code.")
	}
	if programa != "claude" && programa != "codex" {
		programa = "outro"
	}
	chave := PrefixoChave + sortear()
	a := Agente{Nome: nome, Programa: programa, CriadoEm: time.Now().UnixMilli()}
	err := c.b.Transacao(ctx, func(tx *sql.Tx) error {
		var ja bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM agentes WHERE nome = ? COLLATE NOCASE AND removido_em IS NULL)`, nome).Scan(&ja); err != nil {
			return err
		}
		if ja {
			return ErrNomeEmUso
		}
		return tx.QueryRowContext(ctx, `INSERT INTO agentes (nome, programa, chave_hash, criado_em) VALUES (?,?,?,?) RETURNING id`, nome, programa, hashToken(chave), a.CriadoEm).Scan(&a.ID)
	})
	return a, chave, err
}

// Agentes ligados.
func (c *Contas) Agentes(ctx context.Context) ([]Agente, error) {
	linhas, err := c.b.Leitura.QueryContext(ctx, `SELECT id, nome, programa, criado_em, visto_em FROM agentes WHERE removido_em IS NULL ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	saida := []Agente{}
	for linhas.Next() {
		var a Agente
		if err := linhas.Scan(&a.ID, &a.Nome, &a.Programa, &a.CriadoEm, &a.VistoEm); err != nil {
			return nil, err
		}
		saida = append(saida, a)
	}
	return saida, linhas.Err()
}

// RemoverAgente corta o acesso na hora. As perguntas dele ficam.
func (c *Contas) RemoverAgente(ctx context.Context, id int64) error {
	return umaLinha(c.b.Escrita.ExecContext(ctx, `UPDATE agentes SET removido_em = ? WHERE id = ? AND removido_em IS NULL`, time.Now().UnixMilli(), id))
}

// Visto anota que o programa usou a chave, para a tela mostrar que conectou.
func (c *Contas) Visto(ctx context.Context, agente int64) error {
	_, err := c.b.Escrita.ExecContext(ctx, `UPDATE agentes SET visto_em=max(coalesce(visto_em,0),?) WHERE id=?`, time.Now().UnixMilli(), agente)
	return err
}

// AgenteDaChave confere a chave. Nunca aceita o token de uma sessão.
func (c *Contas) AgenteDaChave(ctx context.Context, chave string) (Agente, error) {
	if !strings.HasPrefix(chave, PrefixoChave) || len(chave) > 100 {
		return Agente{}, ErrSemSessao
	}
	var a Agente
	err := c.b.Leitura.QueryRowContext(ctx, `SELECT id, nome, criado_em, visto_em FROM agentes WHERE chave_hash = ? AND removido_em IS NULL`, hashToken(chave)).Scan(&a.ID, &a.Nome, &a.CriadoEm, &a.VistoEm)
	if errors.Is(err, sql.ErrNoRows) {
		return Agente{}, ErrSemSessao
	}
	return a, err
}
