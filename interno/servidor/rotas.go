package servidor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	_ "image/gif"  // só para medir
	_ "image/jpeg" // idem
	_ "image/png"  // idem
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	aplicativo "github.com/flavio-cesar/aval/celular"
	"github.com/flavio-cesar/aval/interno/agente"
	"github.com/flavio-cesar/aval/interno/contas"
	"github.com/flavio-cesar/aval/interno/decisoes"
	"github.com/flavio-cesar/aval/marca"
)

const maxImagem = 8 << 20

func (s *Servidor) rotas(t *tela) http.Handler {
	api := http.NewServeMux()
	api.Handle("GET /api/estado", s.publico(s.estado))
	api.Handle("POST /api/comecar", s.publico(s.comecar))
	api.Handle("POST /api/entrar", s.publico(s.entrar))
	api.Handle("POST /api/sair", s.publico(func(p *pedido) (any, error) {
		// Sem o selo, só esquece o cookie deste navegador: outro programa em
		// localhost não encerra a sessão de verdade.
		_, err := s.contas.Quem(p.Context(), p.token, p.Header.Get(cabecalhoSelo))
		if err == nil {
			err = s.contas.Sair(p.Context(), p.token)
			s.ponte.publicar() // as telas da mesma sessão fecham na hora
		} else if errors.Is(err, contas.ErrSemSessao) {
			err = nil
		}
		s.gravarCookie(p, "", time.Unix(1, 0))
		return nil, err
	}))

	d := func(rota string, f funcao) { api.Handle(rota, s.dono(f)) }
	d("GET /api/painel", func(p *pedido) (any, error) { return s.Decisoes.Ver(p.Context()) })
	d("GET /api/decisoes", func(p *pedido) (any, error) {
		q := p.URL.Query()
		if len(q.Get("busca")) > 200 {
			return nil, errPedido
		}
		f := decisoes.FiltroHistorico{Busca: q.Get("busca"), Tipo: q.Get("tipo"), Lixeira: q.Get("lixeira") == "1"}
		f.Frente, _ = strconv.ParseInt(q.Get("frente"), 10, 64)
		f.Antes, _ = strconv.ParseInt(q.Get("antes"), 10, 64)
		return s.Decisoes.Decididas(p.Context(), f)
	})
	d("GET /api/perguntas/{id}", func(p *pedido) (any, error) { return s.Decisoes.VerPergunta(p.Context(), p.PathValue("id")) })
	d("PATCH /api/perguntas/{id}", func(p *pedido) (any, error) {
		v, err := ler[struct {
			Urgencia int
			Frente   int64
		}](p)
		if err != nil {
			return nil, err
		}
		return nil, s.Decisoes.Organizar(p.Context(), p.PathValue("id"), v.Urgencia, v.Frente)
	})
	d("POST /api/perguntas/{id}/lixeira", func(p *pedido) (any, error) {
		v, err := ler[struct{ Sim bool }](p)
		if err != nil {
			return nil, err
		}
		return nil, s.Decisoes.Lixeira(p.Context(), p.PathValue("id"), v.Sim)
	})
	d("POST /api/entregar", func(p *pedido) (any, error) {
		v, err := ler[struct{ Perguntas []string }](p)
		if err != nil {
			return nil, err
		}
		n, err := s.Decisoes.Entregar(p.Context(), v.Perguntas)
		return map[string]int64{"entregues": n}, err
	})
	d("PUT /api/eu/acumular", func(p *pedido) (any, error) {
		v, err := ler[struct{ Sim bool }](p)
		if err != nil {
			return nil, err
		}
		_, err = s.b.Escrita.ExecContext(p.Context(), `UPDATE conta SET acumular=?`, v.Sim)
		if err == nil && !v.Sim { // parou de acumular: o que estava guardado sai
			_, err = s.Decisoes.Entregar(p.Context(), nil)
		}
		s.ponte.publicar()
		return nil, err
	})
	d("PATCH /api/frentes/{id}", func(p *pedido) (any, error) {
		v, err := ler[struct {
			Nome, Icone string
			Cor         int
		}](p)
		if err != nil {
			return nil, err
		}
		return nil, s.Decisoes.MudarFrente(p.Context(), p.id("id"), v.Nome, v.Icone, v.Cor)
	})
	d("POST /api/perguntas/{id}/responder", func(p *pedido) (any, error) {
		v, err := ler[decisoes.NovaResposta](p)
		if err != nil {
			return nil, err
		}
		return s.Decisoes.Responder(p.Context(), p.PathValue("id"), v)
	})
	d("POST /api/perguntas/{id}/ler", func(p *pedido) (any, error) {
		v, err := ler[struct {
			Versao int
			Viu    bool
		}](p)
		if err != nil {
			return nil, err
		}
		return nil, s.Decisoes.Ler(p.Context(), p.PathValue("id"), v.Versao, v.Viu)
	})
	d("POST /api/perguntas/{id}/adiar", func(p *pedido) (any, error) {
		v, err := ler[struct {
			Versao int
			Ate    int64
		}](p)
		if err != nil {
			return nil, err
		}
		return nil, s.Decisoes.Adiar(p.Context(), p.PathValue("id"), v.Versao, v.Ate)
	})
	d("POST /api/respostas/{id}/desfazer", func(p *pedido) (any, error) { return nil, s.Decisoes.Desfazer(p.Context(), p.PathValue("id")) })
	d("POST /api/frentes/{id}/arquivar", func(p *pedido) (any, error) {
		v, err := ler[struct{ Sim bool }](p)
		if err != nil {
			return nil, err
		}
		return nil, s.Decisoes.ArquivarFrente(p.Context(), p.id("id"), v.Sim)
	})
	d("GET /api/imagens/{id}", s.verImagem)
	d("GET /api/eu", s.euSou)
	d("POST /api/eu/senha", s.trocarSenha)
	d("DELETE /api/eu/sessoes/{id}", func(p *pedido) (any, error) {
		defer s.ponte.publicar()
		return nil, s.contas.EncerrarSessao(p.Context(), p.PathValue("id"))
	})
	d("PUT /api/eu/aviso-aberto", func(p *pedido) (any, error) {
		v, err := ler[struct{ Sim bool }](p)
		if err != nil {
			return nil, err
		}
		_, err = s.b.Escrita.ExecContext(p.Context(), `UPDATE conta SET aviso_aberto=?`, v.Sim)
		return nil, err
	})
	d("GET /api/agentes", func(p *pedido) (any, error) { return s.contas.Agentes(p.Context()) })
	d("POST /api/agentes", func(p *pedido) (any, error) {
		v, err := ler[struct{ Nome, Programa string }](p)
		if err != nil {
			return nil, err
		}
		a, chave, err := s.contas.CriarAgente(p.Context(), v.Nome, v.Programa)
		if err != nil {
			return nil, err
		}
		return map[string]any{"agente": a, "chave": chave, "codigo": s.ligacoes.nova(a.Nome, chave)}, nil
	})
	d("DELETE /api/agentes/{id}", func(p *pedido) (any, error) { return nil, s.contas.RemoverAgente(p.Context(), p.id("id")) })
	d("POST /api/aparelhos", func(p *pedido) (any, error) {
		v, err := ler[struct{ Endereco, P256dh, Auth, Nome string }](p)
		if err != nil {
			return nil, err
		}
		return nil, s.motor.Inscrever(p.Context(), contas.HashDaSessao(p.token), v.Nome, v.Endereco, v.P256dh, v.Auth)
	})
	d("POST /api/aparelhos/desligar", func(p *pedido) (any, error) {
		v, err := ler[struct {
			ID       int64
			Endereco string
		}](p)
		if err != nil {
			return nil, err
		}
		return nil, s.motor.Desligar(p.Context(), v.ID, v.Endereco)
	})
	d("POST /api/aparelhos/testar", func(p *pedido) (any, error) {
		v, err := ler[struct{ Endereco string }](p)
		if err != nil {
			return nil, err
		}
		if !s.freio.tentar(limite{"teste-push", 5, time.Minute}) {
			return nil, errMuitas
		}
		return nil, s.motor.Testar(p.Context(), v.Endereco)
	})
	s.rotasDoCelular(d)
	api.HandleFunc("GET /api/ao-vivo", s.aoVivo)
	perdido := func(w http.ResponseWriter, _ *http.Request) {
		responder(w, http.StatusNotFound, falha{Erro: "Não achei isso aqui."})
	}
	api.HandleFunc("/api/", perdido)

	ag := http.NewServeMux()
	a := func(rota string, f funcao) { ag.Handle(rota, s.deAgente(128<<10, f)) }
	a("GET /agente/v1/eu", func(p *pedido) (any, error) {
		return map[string]string{"nome": p.agente.Nome}, s.contas.Visto(p.Context(), p.agente.ID)
	})
	a("POST /agente/v1/perguntas", func(p *pedido) (any, error) {
		b, err := ler[json.RawMessage](p)
		if err != nil {
			return nil, err
		}
		var v decisoes.Pedido
		if err := decisoes.LerCampos(b, &v); err != nil {
			return nil, err
		}
		return s.Decisoes.Perguntar(p.Context(), p.agente, v)
	})
	a("PUT /agente/v1/perguntas/{id}", func(p *pedido) (any, error) {
		v, err := ler[json.RawMessage](p)
		if err != nil {
			return nil, err
		}
		return s.Decisoes.Atualizar(p.Context(), p.agente, p.PathValue("id"), v)
	})
	a("POST /agente/v1/perguntas/{id}/retirar", func(p *pedido) (any, error) {
		v, err := ler[struct{ Motivo string }](p)
		if err != nil {
			return nil, err
		}
		return nil, s.Decisoes.Retirar(p.Context(), p.agente, p.PathValue("id"), v.Motivo)
	})
	a("GET /agente/v1/perguntas", func(p *pedido) (any, error) {
		q := p.URL.Query()
		return s.Decisoes.Minhas(p.Context(), p.agente, nil, q.Get("conversa"), q.Get("todas") == "1")
	})
	a("POST /agente/v1/respostas", s.buscarRespostas)
	a("POST /agente/v1/respostas/confirmar", func(p *pedido) (any, error) {
		v, err := ler[struct{ IDs []string }](p)
		if err != nil {
			return nil, err
		}
		n, err := s.Decisoes.Confirmar(p.Context(), p.agente, v.IDs)
		return map[string]int64{"confirmadas": n}, err
	})
	a("GET /agente/v1/decisoes", func(p *pedido) (any, error) {
		return s.Decisoes.Decisoes(p.Context(), p.agente, p.URL.Query().Get("busca"))
	})
	a("PUT /agente/v1/andamento", func(p *pedido) (any, error) {
		v, err := ler[decisoes.Andamento](p)
		if err != nil {
			return nil, err
		}
		return nil, s.Decisoes.Andar(p.Context(), p.agente, v)
	})
	a("POST /agente/v1/assumir", func(p *pedido) (any, error) {
		v, err := ler[struct{ Frente, Conversa string }](p)
		if err != nil {
			return nil, err
		}
		n, err := s.Decisoes.Assumir(p.Context(), p.agente, v.Frente, v.Conversa)
		return map[string]int64{"assumidas": n}, err
	})
	a("POST /agente/v1/celular", s.convidarPeloAgente)
	ag.Handle("POST /agente/v1/ligar", s.publico(s.ligarAgente))
	ag.Handle("POST /agente/v1/imagens", s.deAgente(maxImagem, s.receberImagem))
	ag.HandleFunc("/agente/", perdido)

	m := http.NewServeMux()
	// Barra pedidos de outros sites. Agente não usa navegador nem cookie.
	mesmoSite := http.NewCrossOriginProtection()
	m.Handle("/api/", mesmoSite.Handler(api))
	m.Handle("/agente/", mesmoSite.Handler(ag))
	m.Handle("/mcp", mesmoSite.Handler(s.mcp(ag)))
	m.HandleFunc("GET /saude", func(w http.ResponseWriter, r *http.Request) {
		if err := s.b.Leitura.PingContext(r.Context()); err != nil {
			http.Error(w, "banco fora", http.StatusServiceUnavailable)
			return
		}
		io.WriteString(w, "ok\n") //nolint:errcheck // texto fixo
	})
	m.HandleFunc("GET /aplicativo.apk", baixarAPK)
	m.Handle("/", t)
	return s.protegido(m)
}

// porDentro faz o servidor MCP usar as mesmas rotas do agente, sem rede.
type porDentro struct{ h http.Handler }

func (t porDentro) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	if r.Body == nil {
		r.Body = http.NoBody
	}
	r.RequestURI = ""
	w := httptest.NewRecorder()
	t.h.ServeHTTP(w, r)
	return w.Result(), nil
}

func (s *Servidor) mcp(rotas http.Handler) http.Handler {
	h := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		c := &agente.Cliente{Endereco: "http://painel", Chave: chaveDe(r), SemArquivos: true, HTTP: &http.Client{Transport: porDentro{rotas}}}
		if c.Conversa = r.Header.Get("X-Conversa"); c.Conversa == "" || len(c.Conversa) > 80 {
			c.Conversa = "mcp"
			if a, err := s.contas.AgenteDaChave(r.Context(), c.Chave); err == nil {
				c.Conversa = a.Nome
			}
		}
		return agente.ServidorMCP(c, marca.Atual.Nome, s.versao)
		// O Host já é conferido em protegido, com a lista deste painel.
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, DisableLocalhostProtection: true})
	return s.deAgenteBruto(h)
}

// deAgenteBruto barra o MCP sem chave antes de qualquer leitura.
func (s *Servidor) deAgenteBruto(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := s.agenteDe(r); err != nil {
			if errors.Is(err, contas.ErrSemSessao) {
				w.Header().Set("WWW-Authenticate", "Bearer")
			}
			s.erro(w, r, err)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
		h.ServeHTTP(w, r)
	})
}

// buscarRespostas confirma o que o agente já leu, entrega o que está pronto e,
// se não houver nada, segura o pedido até aparecer.
func (s *Servidor) buscarRespostas(p *pedido) (any, error) {
	v, err := ler[struct {
		IDs, Confirmar []string
		Conversa       string
		EsperaS        int `json:"espera_s"`
	}](p)
	if err != nil {
		return nil, err
	}
	if _, err := s.Decisoes.Confirmar(p.Context(), p.agente, v.Confirmar); err != nil {
		return nil, err
	}
	ctx, cancelar := context.WithTimeout(p.Context(), time.Duration(min(max(v.EsperaS, 0), 50))*time.Second)
	defer cancelar()
	http.NewResponseController(p.w).SetWriteDeadline(time.Now().Add(80 * time.Second)) //nolint:errcheck // por dentro do MCP não há conexão
	var sino chan struct{}
	if v.EsperaS > 0 {
		var ok bool
		if sino, ok = s.ponte.entrar(p.agente.ID); !ok {
			return nil, errMuitas
		}
		defer s.ponte.sair(sino)
	}
	// O relógio cobre o fim do prazo de desfazer, que não gera aviso.
	relogio := time.NewTicker(time.Second)
	defer relogio.Stop()
	f := decisoes.Filtro{IDs: v.IDs, Conversa: v.Conversa, SoLiberadas: v.EsperaS > 0}
	for {
		// Agente desligado no meio da espera não recebe mais nada.
		if _, err := s.contas.AgenteDaChave(p.Context(), chaveDe(p.Request)); err != nil {
			return nil, err
		}
		prontas, err := s.Decisoes.Buscar(p.Context(), p.agente, f)
		if err != nil {
			return nil, err
		}
		if len(prontas) > 0 || v.EsperaS <= 0 || ctx.Err() != nil {
			esperando, err := s.Decisoes.Minhas(p.Context(), p.agente, v.IDs, v.Conversa, false)
			if err != nil {
				return nil, err
			}
			r := map[string]any{"respostas": prontas, "esperando": esperando}
			if len(prontas) == 0 {
				r["aviso"] = "Nenhuma resposta nova. Silêncio não é sim."
			}
			return r, nil
		}
		select {
		case <-ctx.Done():
			if p.Context().Err() != nil { // o agente desligou: não reserva nada
				return nil, p.Context().Err()
			}
		case <-sino:
		case <-relogio.C:
		}
	}
}

func (s *Servidor) receberImagem(p *pedido) (any, error) {
	b, err := io.ReadAll(p.Body)
	if err != nil {
		return nil, err
	}
	tipo := http.DetectContentType(b)
	switch tipo {
	case "image/png", "image/jpeg", "image/webp", "image/gif":
	default:
		return nil, contas.Recusa("", "Só entra imagem PNG, JPEG, WebP ou GIF.")
	}
	var larg, alt int
	if c, _, err := image.DecodeConfig(bytes.NewReader(b)); err == nil {
		larg, alt = c.Width, c.Height
	} else if tipo != "image/webp" { // o Go não lê WebP sem outra biblioteca
		return nil, contas.Recusa("", "Esse arquivo de imagem está estragado.")
	}
	if larg > 12000 || alt > 12000 || larg*alt > 40_000_000 {
		return nil, contas.Recusa("", "A imagem é grande demais. Mande com até 40 milhões de pontos.")
	}
	id, err := s.Decisoes.GuardarImagem(p.Context(), p.agente, tipo, larg, alt, b)
	return map[string]string{"id": id}, err
}

func (s *Servidor) verImagem(p *pedido) (any, error) {
	tipo, b, err := s.Decisoes.Imagem(p.Context(), p.PathValue("id"))
	if err != nil {
		return nil, err
	}
	h := p.w.Header()
	h.Set("Content-Type", tipo)
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cache-Control", "no-store")
	http.ServeContent(p.w, p.Request, "", time.Time{}, bytes.NewReader(b))
	return escrito, nil
}

// escrito marca que a função já respondeu sozinha.
var escrito = &struct{}{}

func (s *Servidor) estado(p *pedido) (any, error) {
	tem, err := s.contas.TemDono(p.Context())
	e := map[string]any{"pronto": tem, "marca": marca.Atual.Nome}
	if s.exemplo != nil {
		e["exemplo"] = s.exemplo
	}
	return e, err
}

func (s *Servidor) comecar(p *pedido) (any, error) {
	v, err := ler[struct{ Codigo, Nome, Email, Senha string }](p)
	if err != nil {
		return nil, err
	}
	// Só por endereço: o código tem 40 bits, e um limite geral deixaria qualquer
	// um trancar o primeiro acesso do dono.
	if !s.freio.tentar(limite{"comecar:" + s.rede(p.Request), 5, 15 * time.Minute}) {
		return nil, errMuitas
	}
	if !s.codigoConfere(v.Codigo) {
		return nil, contas.Recusa("codigo", "O código não confere. Ele aparece na janela onde o painel foi ligado.")
	}
	u, err := s.contas.Comecar(p.Context(), v.Nome, v.Email, v.Senha)
	if err != nil {
		return nil, err
	}
	return s.abrir(p, u)
}

// atrasoDoLogin é trocado nos testes.
var atrasoDoLogin = 3 * time.Second

// filaDoLogin deixa passar uma tentativa a cada atrasoDoLogin, no total. Quem
// ataca de muitos endereços ganha uma fila, e o dono continua podendo entrar.
func (s *Servidor) filaDoLogin(ctx context.Context) error {
	if s.naFila.Add(1) > 12 {
		s.naFila.Add(-1)
		return errMuitas
	}
	defer s.naFila.Add(-1)
	select {
	case s.vezDoLogin <- struct{}{}:
		defer func() { <-s.vezDoLogin }()
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(atrasoDoLogin):
		return nil
	}
}

func (s *Servidor) entrar(p *pedido) (any, error) {
	v, err := ler[struct{ Email, Senha string }](p)
	if err != nil {
		return nil, err
	}
	// O limite apertado é por pessoa e endereço juntos.
	ip, email := s.rede(p.Request), strings.ToLower(strings.TrimSpace(v.Email))
	limites := []limite{{"par:" + ip + "|" + email, 5, 15 * time.Minute}, {"ip:" + ip, 20, 15 * time.Minute}}
	if !s.freio.tentar(limites...) {
		return nil, errMuitas
	}
	// Muita gente errando o mesmo e-mail só deixa a entrada mais lenta. Recusar
	// trancaria o dono num aparelho novo.
	todos := limite{"email:" + email, 60, 30 * time.Second}
	if !s.conhecido(p.Request, email) && !s.freio.tentar(todos) {
		if err := s.filaDoLogin(p.Context()); err != nil {
			return nil, err
		}
	}
	u, err := s.contas.Entrar(p.Context(), v.Email, v.Senha)
	if err != nil {
		return nil, err
	}
	s.freio.acertou(append(limites, todos)...)
	r, err := s.abrir(p, u)
	if err == nil {
		s.lembrarAparelho(p, email)
	}
	return r, err
}

func (s *Servidor) abrir(p *pedido, u contas.Usuario) (any, error) {
	token, selo, expira, err := s.contas.AbrirSessao(p.Context(), u.ID, p.UserAgent())
	if err != nil {
		return nil, err
	}
	s.gravarCookie(p, token, expira)
	return map[string]string{"nome": u.Nome, "email": u.Email, "selo": selo}, nil
}

func (s *Servidor) euSou(p *pedido) (any, error) {
	sessoes, err := s.contas.Sessoes(p.Context(), p.token)
	if err != nil {
		return nil, err
	}
	aparelhos, err := s.motor.Aparelhos(p.Context())
	if err != nil {
		return nil, err
	}
	celulares, err := s.celulares(p.Context())
	if err != nil {
		return nil, err
	}
	var aberto, acumular bool
	if err := s.b.Leitura.QueryRowContext(p.Context(), `SELECT aviso_aberto, acumular FROM conta`).Scan(&aberto, &acumular); err != nil {
		return nil, err
	}
	return map[string]any{"eu": p.eu, "sessoes": sessoes, "aparelhos": aparelhos, "avisoAberto": aberto, "acumular": acumular, "programa": s.programa(p.Request), "sistema": runtime.GOOS, "chavePush": s.motor.Publica(p.Context()), "versao": s.versao, "servidor": s.https(p.Request),
		"celulares": celulares, "aceitaCelular": s.celular != nil, "temApk": len(aplicativo.APK()) > 0}, nil
}

// programa é o caminho deste executável, para a tela montar o comando pronto. Só
// vale quando quem olha está neste computador.
func (s *Servidor) programa(r *http.Request) string {
	if s.https(r) || peloCelular(r) {
		return ""
	}
	eu, err := os.Executable()
	if err != nil {
		return ""
	}
	return eu
}

func (s *Servidor) trocarSenha(p *pedido) (any, error) {
	v, err := ler[struct{ Atual, Nova string }](p)
	if err != nil {
		return nil, err
	}
	l := limite{"senha", 5, 15 * time.Minute}
	if !s.freio.tentar(l) {
		return nil, errMuitas
	}
	err = s.contas.TrocarSenha(p.Context(), v.Atual, v.Nova, p.token)
	s.ponte.publicar()
	var e *contas.Erro
	if err == nil || errors.As(err, &e) && e.Campo != "atual" {
		s.freio.acertou(l)
	}
	return nil, err
}
