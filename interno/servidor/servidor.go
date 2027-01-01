// Package servidor expõe três portas: /api para o dono, com sessão; /agente/v1
// e /mcp para os agentes, com chave; e a tela.
package servidor

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/flavio-cesar/aval/interno/banco"
	"github.com/flavio-cesar/aval/interno/celular"
	"github.com/flavio-cesar/aval/interno/contas"
	"github.com/flavio-cesar/aval/interno/decisoes"
	"github.com/flavio-cesar/aval/interno/notificar"
)

// Opcoes do servidor.
type Opcoes struct {
	Banco    *banco.Banco
	Tela     fs.FS
	Enviador notificar.Enviador
	Log      *slog.Logger
	// AtrasDeProxy confia em X-Forwarded-For e X-Forwarded-Proto.
	AtrasDeProxy bool
	// Hosts aceitos no cabeçalho Host. Vazio aceita qualquer um (o proxy decide).
	// No uso local, impede que um site aponte o nome dele para esta máquina.
	Hosts []string
	// Exemplo oferece a entrada com um toque.
	Exemplo *Acesso
	Versao  string
	// PortaCelular é onde o aplicativo do celular fala com este computador. Vazio
	// desliga essa parte.
	PortaCelular string
}

// Acesso do painel de exemplo.
type Acesso struct {
	Email string `json:"email"`
	Senha string `json:"senha"`
}

// Servidor junta os serviços.
type Servidor struct {
	b          *banco.Banco
	contas     *contas.Contas
	Decisoes   *decisoes.Servico
	motor      *notificar.Motor
	celular    *celular.Central
	ponte      *ponte
	log        *slog.Logger
	proxy      bool
	hosts      map[string]bool
	exemplo    *Acesso
	versao     string
	codigo     string
	freio      *freio
	ritmo      *ritmo
	ligacoes   ligacoes
	naFila     atomic.Int32
	vezDoLogin chan struct{}
	http       http.Handler
}

// Novo monta o servidor.
func Novo(o Opcoes) (*Servidor, error) {
	s := &Servidor{b: o.Banco, contas: contas.Novo(o.Banco), Decisoes: decisoes.Novo(o.Banco), ponte: novaPonte(), log: o.Log, proxy: o.AtrasDeProxy, exemplo: o.Exemplo, versao: o.Versao, freio: novoFreio(), ritmo: novoRitmo(), vezDoLogin: make(chan struct{}, 1)}
	if len(o.Hosts) > 0 {
		s.hosts = map[string]bool{}
		for _, h := range o.Hosts {
			s.hosts[strings.ToLower(h)] = true
		}
	}
	s.Decisoes.Mudou = s.ponte.publicar
	s.motor = notificar.Novo(o.Banco, s.Decisoes, o.Enviador, o.Log)
	if o.PortaCelular != "" {
		s.celular = celular.Nova(o.Banco, o.Log, o.PortaCelular)
		s.celular.Pendente = s.motor.Desde
		s.motor.NoAplicativo = func(aviso any) { s.celular.Avisar(0, aviso) }
		s.celular.Ligou = func(nome string) {
			s.ponte.publicar()
			if err := s.motor.Recado(context.Background(), "Celular novo ligado ao painel", nome+". Se não foi você, desligue em Ajustes.", "celular"); err != nil {
				s.log.Error("avisar do celular novo", "erro", err)
			}
		}
	}
	tem, err := s.contas.TemDono(context.Background())
	if err != nil {
		return nil, err
	}
	if !tem {
		b := make([]byte, 5)
		rand.Read(b)
		s.codigo = strings.ToUpper(hex.EncodeToString(b))
	}
	t, err := novaTela(o.Tela)
	if err != nil {
		return nil, err
	}
	s.http = s.rotas(t)
	return s, nil
}

// Contas do painel, para o comando de linha.
func (s *Servidor) Contas() *contas.Contas { return s.contas }

// Codigo é o código do primeiro acesso, vazio depois que o painel tem dono.
func (s *Servidor) Codigo() string { return s.codigo }

// ServeHTTP atende os pedidos.
func (s *Servidor) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.http.ServeHTTP(w, r) }

// Trabalhar roda as filas até o contexto acabar.
func (s *Servidor) Trabalhar(ctx context.Context) {
	var g sync.WaitGroup
	if s.celular != nil {
		g.Go(func() { s.celular.Trabalhar(ctx) })
	}
	s.motor.Trabalhar(ctx)
	g.Wait()
}

// Celular atende o aplicativo, ou nil se essa parte estiver desligada.
func (s *Servidor) Celular() *celular.Central { return s.celular }

type doCelular struct{}

// Contexto marca os pedidos que chegam pelo aplicativo do celular.
func Contexto(ctx context.Context, n net.Conn) context.Context {
	if celular.DeCelular(n) {
		return context.WithValue(ctx, doCelular{}, true)
	}
	return ctx
}

func peloCelular(r *http.Request) bool { return r.Context().Value(doCelular{}) != nil }

type pedido struct {
	*http.Request
	w      http.ResponseWriter
	eu     contas.Usuario
	agente contas.Agente
	token  string
}

type funcao func(p *pedido) (any, error)

type falha struct {
	Erro   string `json:"erro"`
	Campo  string `json:"campo,omitempty"`
	Motivo string `json:"motivo,omitempty"`
}

func responder(w http.ResponseWriter, codigo int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(codigo)
	json.NewEncoder(w).Encode(v) //nolint:errcheck // o cliente pode ter ido embora
}

func (s *Servidor) responde(p *pedido, f funcao) {
	v, err := f(p)
	switch {
	case err != nil:
		s.erro(p.w, p.Request, err)
	case v == escrito:
	case v == nil:
		p.w.WriteHeader(http.StatusNoContent)
	default:
		responder(p.w, http.StatusOK, v)
	}
}

// publico atende sem login.
func (s *Servidor) publico(f funcao) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		s.responde(&pedido{Request: r, w: w, token: s.lerCookie(r)}, f)
	})
}

// dono exige a sessão. Chave de agente não serve aqui.
func (s *Servidor) dono(f funcao) http.Handler {
	return s.publico(func(p *pedido) (v any, err error) {
		if p.eu, err = s.contas.Quem(p.Context(), p.token, p.Header.Get(cabecalhoSelo)); err != nil {
			return nil, err
		}
		return f(p)
	})
}

// deAgente exige a chave de agente. Cookie de sessão não serve aqui.
func (s *Servidor) deAgente(maximo int64, f funcao) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maximo)
		a, err := s.agenteDe(r)
		if err != nil {
			if errors.Is(err, contas.ErrSemSessao) {
				w.Header().Set("WWW-Authenticate", "Bearer")
				responder(w, http.StatusUnauthorized, falha{Erro: "A chave deste agente não vale. Ligue de novo pelo painel, em Conexões MCP."})
				return
			}
			s.erro(w, r, err)
			return
		}
		s.responde(&pedido{Request: r, w: w, agente: a}, f)
	})
}

func chaveDe(r *http.Request) string {
	c, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return ""
	}
	return strings.TrimSpace(c)
}

func (s *Servidor) agenteDe(r *http.Request) (contas.Agente, error) {
	a, err := s.contas.AgenteDaChave(r.Context(), chaveDe(r))
	if err == nil && !s.ritmo.pode(a.ID) {
		err = errMuitas
	}
	return a, err
}

func (s *Servidor) erro(w http.ResponseWriter, r *http.Request, err error) {
	var e *contas.Erro
	var c *decisoes.Conflito
	var grande *http.MaxBytesError
	switch {
	case errors.As(err, &e):
		responder(w, http.StatusUnprocessableEntity, falha{Erro: e.Texto, Campo: e.Campo})
	case errors.As(err, &c):
		responder(w, http.StatusConflict, falha{Erro: c.Texto, Motivo: c.Motivo})
	case errors.Is(err, decisoes.ErrConfirmar):
		responder(w, http.StatusPreconditionRequired, falha{Erro: "Essa ação não tem volta. Confirme antes.", Motivo: "confirmar"})
	case errors.Is(err, contas.ErrSemSessao):
		responder(w, http.StatusUnauthorized, falha{Erro: "Entre de novo para continuar."})
	case errors.Is(err, contas.ErrNaoAchei):
		responder(w, http.StatusNotFound, falha{Erro: "Não achei isso aqui."})
	case errors.Is(err, errMuitas):
		w.Header().Set("Retry-After", "60")
		responder(w, http.StatusTooManyRequests, falha{Erro: "Muitas tentativas. Espere um pouco e tente de novo."})
	case errors.As(err, &grande):
		responder(w, http.StatusRequestEntityTooLarge, falha{Erro: "Isso passou do tamanho permitido."})
	case errors.Is(err, errPedido):
		responder(w, http.StatusBadRequest, falha{Erro: "O pedido veio incompleto ou fora do formato."})
	case r.Context().Err() != nil:
		// Quem pediu foi embora no meio.
	default:
		s.log.Error("pedido falhou", "metodo", r.Method, "rota", r.Pattern, "erro", err)
		responder(w, http.StatusInternalServerError, falha{Erro: "Deu erro aqui no painel. Tente de novo."})
	}
}

var (
	errPedido = errors.New("pedido inválido")
	errMuitas = errors.New("muitas tentativas")
)

func ler[T any](p *pedido) (T, error) {
	var v T
	d := json.NewDecoder(p.Body)
	if err := d.Decode(&v); err != nil {
		return v, errors.Join(errPedido, err)
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return v, errPedido
	}
	return v, nil
}

func (p *pedido) id(nome string) int64 {
	var id int64
	for _, c := range p.PathValue(nome) {
		if c < '0' || c > '9' || id > 1<<50 {
			return 0
		}
		id = id*10 + int64(c-'0')
	}
	return id
}

// ---- cookie, origem e endereço ----

const (
	cookieSeguro = "__Host-decisoes"
	cookieLocal  = "decisoes"
	// cabecalhoSelo prova que o pedido vem da tela deste painel, e não de outro
	// programa em localhost que recebeu o mesmo cookie.
	cabecalhoSelo = "X-Painel-Selo"
)

func (s *Servidor) https(r *http.Request) bool {
	return r.TLS != nil || (s.doProxy(r) && r.Header.Get("X-Forwarded-Proto") == "https")
}

// redeDoTunel é a faixa usada por Tailscale e parecidos.
var redeDoTunel = net.IPNet{IP: net.IPv4(100, 64, 0, 0).To4(), Mask: net.CIDRMask(10, 32)}

// doProxy diz se o pedido veio mesmo do nosso proxy: ele fica nesta máquina ou
// na rede interna. Quem chega direto da internet pode escrever o que quiser.
func (s *Servidor) doProxy(r *http.Request) bool {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if !s.proxy || err != nil {
		return false
	}
	ip := net.ParseIP(h)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate() || redeDoTunel.Contains(ip))
}

// lerCookie aceita um nome só. Em https, o cookie comum poderia ter sido
// plantado por um subdomínio vizinho.
func (s *Servidor) lerCookie(r *http.Request) string {
	nome := cookieLocal
	if s.https(r) {
		nome = cookieSeguro
	}
	// Outro programa em localhost pode plantar um cookie com o mesmo nome e um
	// caminho mais específico, que chega primeiro: vale o que abre uma sessão.
	primeiro := ""
	for i, c := range r.CookiesNamed(nome) {
		if i >= 8 {
			break
		}
		if len(c.Value) > 100 || c.Value == "" {
			continue
		}
		if s.contas.Aberta(r.Context(), c.Value) == nil {
			return c.Value
		}
		if primeiro == "" {
			primeiro = c.Value
		}
	}
	return primeiro
}

func (s *Servidor) gravarCookie(p *pedido, token string, expira time.Time) {
	c := &http.Cookie{Name: cookieLocal, Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Expires: expira}
	if s.https(p.Request) {
		c.Name, c.Secure = cookieSeguro, true
	}
	if token == "" {
		c.MaxAge = -1
	}
	http.SetCookie(p.w, c)
}

func (s *Servidor) ip(r *http.Request) string {
	if s.doProxy(r) {
		// Vale o último endereço da última linha: é o que o nosso proxy escreveu.
		if v := strings.Join(r.Header.Values("X-Forwarded-For"), ","); v != "" {
			partes := strings.Split(v, ",")
			return strings.TrimSpace(partes[len(partes)-1])
		}
	}
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

// rede é o endereço para contar tentativas. Em IPv6 conta o bloco inteiro.
func (s *Servidor) rede(r *http.Request) string {
	h := s.ip(r)
	if ip, err := netip.ParseAddr(h); err == nil && ip.Unmap().Is6() {
		if bloco, err := ip.WithZone("").Prefix(64); err == nil {
			return bloco.String()
		}
	}
	return h
}

const (
	cookieAparelho = "decisoes-aparelho"
	lugarAparelho  = "cookie.aparelho"
)

// lembrarAparelho marca que o dono já entrou por aqui. Quem fica errando a
// senha dele de outro lugar não consegue mais trancar este aparelho.
func (s *Servidor) lembrarAparelho(p *pedido, email string) {
	http.SetCookie(p.w, &http.Cookie{Name: cookieAparelho, Value: base64.RawURLEncoding.EncodeToString(s.b.Cofre.Guardar(lugarAparelho, []byte(email))), Path: "/api/entrar",
		HttpOnly: true, Secure: s.https(p.Request), SameSite: http.SameSiteStrictMode, Expires: time.Now().AddDate(1, 0, 0)})
}

func (s *Servidor) conhecido(r *http.Request, email string) bool {
	c, err := r.Cookie(cookieAparelho)
	if err != nil || len(c.Value) > 600 {
		return false
	}
	b, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil || len(b) == 0 {
		return false
	}
	v, err := s.b.Cofre.Abrir(lugarAparelho, b)
	return err == nil && subtle.ConstantTimeCompare(v, []byte(email)) == 1
}

func (s *Servidor) codigoConfere(c string) bool {
	return s.codigo != "" && subtle.ConstantTimeCompare([]byte(strings.ToUpper(strings.TrimSpace(c))), []byte(s.codigo)) == 1
}

// protegido põe os cabeçalhos de segurança em toda resposta e confere o Host.
func (s *Servidor) protegido(h http.Handler) http.Handler {
	const politica = "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; font-src 'self'; manifest-src 'self'; worker-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := w.Header()
		c.Set("Content-Security-Policy", politica)
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("Referrer-Policy", "no-referrer")
		c.Set("Cross-Origin-Opener-Policy", "same-origin")
		c.Set("Cross-Origin-Resource-Policy", "same-origin")
		c.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
		if s.https(r) {
			c.Set("Strict-Transport-Security", "max-age=31536000")
		}
		if s.hosts != nil {
			nome := strings.ToLower(r.Host)
			if x, _, err := net.SplitHostPort(nome); err == nil {
				nome = x
			}
			if !s.hosts[strings.Trim(nome, "[]")] {
				responder(w, http.StatusMisdirectedRequest, falha{Erro: "Este painel não atende por esse endereço."})
				return
			}
		}
		h.ServeHTTP(w, r)
	})
}
