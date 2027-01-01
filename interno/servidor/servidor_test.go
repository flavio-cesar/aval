package servidor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/flavio-cesar/aval/interno/banco"
)

type mesa struct {
	t     *testing.T
	pasta string
	b     *banco.Banco
	s     *Servidor
	web   *httptest.Server
	dono  *http.Client
	selo  string
	chave string
	outra string
	// salto adianta o relógio do serviço.
	mu    sync.Mutex
	salto time.Duration
}

func (m *mesa) adiantar(d time.Duration) { m.mu.Lock(); m.salto += d; m.mu.Unlock() }

func (m *mesa) ligar() {
	m.t.Helper()
	var err error
	if m.b, err = banco.Abrir(context.Background(), m.pasta); err != nil {
		m.t.Fatal(err)
	}
	if m.s, err = Novo(Opcoes{Banco: m.b, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Hosts: []string{"127.0.0.1", "localhost"}, Versao: "teste"}); err != nil {
		m.t.Fatal(err)
	}
	m.s.Decisoes.Agora = func() time.Time { m.mu.Lock(); defer m.mu.Unlock(); return time.Now().Add(m.salto) }
	m.web = httptest.NewServer(m.s)
}

func (m *mesa) desligar() { m.web.Close(); m.b.Fechar() }

// O que o Tailscale Serve manda: conexão desta máquina, o nome público em Host
// e https em X-Forwarded-Proto.
func TestCelularPelaRedePrivada(t *testing.T) {
	m := montar(t)
	var err error
	if m.s, err = Novo(Opcoes{Banco: m.b, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), AtrasDeProxy: true, Hosts: []string{"localhost", "127.0.0.1", "pc.rede.ts.net"}}); err != nil {
		t.Fatal(err)
	}
	selo := ""
	pedir := func(host, proto, de string, cookie *http.Cookie, metodo, rota, corpo string) *http.Response {
		r := httptest.NewRequest(metodo, "http://127.0.0.1"+rota, strings.NewReader(corpo))
		r.Host, r.RemoteAddr = host, de
		if proto != "" {
			r.Header.Set("X-Forwarded-Proto", proto)
			r.Header.Set("X-Forwarded-For", "100.90.1.2")
		}
		r.Header.Set(cabecalhoSelo, selo)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		m.s.ServeHTTP(w, r)
		return w.Result()
	}
	const login = `{"email":"rafa@exemplo.com.br","senha":"senha de teste"}`
	r := pedir("pc.rede.ts.net", "https", "127.0.0.1:5000", nil, "POST", "/api/entrar", login)
	var e struct{ Selo string }
	json.NewDecoder(r.Body).Decode(&e)
	selo = e.Selo
	var c *http.Cookie
	for _, x := range r.Cookies() {
		if x.Name == cookieSeguro {
			c = x
		}
	}
	if r.StatusCode != 200 || c == nil || !c.Secure || !c.HttpOnly || r.Header.Get("Strict-Transport-Security") == "" {
		t.Fatal(r.StatusCode, r.Cookies())
	}
	if r := pedir("pc.rede.ts.net", "https", "127.0.0.1:5000", c, "GET", "/api/painel", ""); r.StatusCode != 200 {
		t.Fatal(r.StatusCode)
	}
	if r := pedir("outro.rede.ts.net", "https", "127.0.0.1:5000", c, "GET", "/api/painel", ""); r.StatusCode != 421 {
		t.Fatal(r.StatusCode)
	}
	// No próprio computador continua em http, com o cookie comum.
	r = pedir("localhost", "", "127.0.0.1:5000", nil, "POST", "/api/entrar", login)
	if r.StatusCode != 200 || r.Cookies()[0].Name != cookieLocal {
		t.Fatal(r.StatusCode, r.Cookies())
	}
	// Quem não vem do proxy não consegue fingir https.
	if r := pedir("localhost", "https", "203.0.113.9:5000", nil, "POST", "/api/entrar", login); r.Cookies()[0].Name != cookieLocal {
		t.Fatal(r.Cookies())
	}
}

func montar(t *testing.T) *mesa {
	m := &mesa{t: t, pasta: t.TempDir()}
	m.ligar()
	t.Cleanup(func() { m.desligar() })
	j, _ := cookiejar.New(nil)
	m.dono = &http.Client{Jar: j}
	var e struct{ Selo string }
	m.pede("POST", "/api/comecar", map[string]string{"codigo": m.s.Codigo(), "nome": "Rafa", "email": "rafa@exemplo.com.br", "senha": "senha de teste"}, 200, &e)
	m.selo = e.Selo
	var a struct{ Chave string }
	m.pede("POST", "/api/agentes", map[string]string{"nome": "Claude"}, 200, &a)
	m.chave = a.Chave
	m.pede("POST", "/api/agentes", map[string]string{"nome": "Codex"}, 200, &a)
	m.outra = a.Chave
	m.pede("PUT", "/api/eu/acumular", x{"sim": false}, 204, nil) // estes testes olham a saída direta
	return m
}

func (m *mesa) faz(c *http.Client, chave, metodo, rota string, corpo any) (int, []byte) {
	m.t.Helper()
	var r io.Reader
	switch v := corpo.(type) {
	case nil:
	case []byte:
		r = bytes.NewReader(v)
	default:
		b, _ := json.Marshal(v)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(metodo, m.web.URL+rota, r)
	if chave != "" {
		req.Header.Set("Authorization", "Bearer "+chave)
	}
	if c == m.dono {
		req.Header.Set(cabecalhoSelo, m.selo)
	}
	resp, err := c.Do(req)
	if err != nil {
		m.t.Error(err)
		return 0, nil
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b
}

func (m *mesa) confere(rota string, veio, quero int, b []byte, saida any) {
	m.t.Helper()
	if veio != quero {
		m.t.Fatalf("%s: veio %d, queria %d: %s", rota, veio, quero, b)
	}
	if saida != nil {
		if err := json.Unmarshal(b, saida); err != nil {
			m.t.Fatalf("%s: %v: %s", rota, err, b)
		}
	}
}

func (m *mesa) pede(metodo, rota string, corpo any, quero int, saida any) {
	m.t.Helper()
	n, b := m.faz(m.dono, "", metodo, rota, corpo)
	m.confere(rota, n, quero, b, saida)
}

func (m *mesa) agente(chave, metodo, rota string, corpo any, quero int, saida any) {
	m.t.Helper()
	n, b := m.faz(http.DefaultClient, chave, metodo, "/agente/v1"+rota, corpo)
	m.confere(rota, n, quero, b, saida)
}

type x = map[string]any

type resultado struct {
	ID, Estado, Aviso string
	SemVolta          string `json:"sem_volta"`
	Versao            int
	JaDecidido        *struct{ Decisao, Palavras string } `json:"ja_decidido"`
}

func pergunta(mais x) x {
	p := x{"frente": "Loja de Velas", "titulo": "Uso o fundo claro na capa?", "recomendacao": "Sim, lê melhor no celular.", "se_sim": "Fecho a capa clara.", "se_nao": "Refaço com fundo escuro.", "conversa": "loja 1"}
	for k, v := range mais {
		p[k] = v
	}
	return p
}

func (m *mesa) pergunta(mais x) resultado {
	m.t.Helper()
	var r resultado
	m.agente(m.chave, "POST", "/perguntas", pergunta(mais), 200, &r)
	return r
}

var vez int

func resposta(versao int, tipo, texto string, mais x) x {
	vez++
	r := x{"versao": versao, "tipo": tipo, "texto": texto, "chave": fmt.Sprintf("chave-de-teste-%06d", vez)}
	for k, v := range mais {
		r[k] = v
	}
	return r
}

type entregue struct {
	Respostas []struct {
		Resposta, Pergunta, Decisao, Palavras string
		Autoriza, Repetida                    bool
		Corrige                               *struct{ Decisao, Palavras string }
	}
	Esperando []struct{ ID, Estado string }
}

func (m *mesa) busca(chave, conversa string, mais x) entregue {
	m.t.Helper()
	c := x{"conversa": conversa}
	for k, v := range mais {
		c[k] = v
	}
	var e entregue
	m.agente(chave, "POST", "/respostas", c, 200, &e)
	return e
}

type quadro struct {
	Perguntas []struct {
		ID, Estado, Grupo string
		Versao            int
		OQueMudou         string
		NinguemLeu        bool
		Conteudo          struct {
			Titulo, Contexto string
			SemVolta         string `json:"sem_volta"`
			SemVoltaPor      string `json:"sem_volta_por"`
		}
		Resposta  *struct{ ID, Tipo, Texto string }
		Antes     *struct{ Resposta struct{ Tipo, Texto string } }
		JaDecidiu *struct{ Decisao, Palavras string }
	}
	Frentes []struct {
		ID                         int64
		Nome, Estado, Texto, Icone string
	}
}

func (m *mesa) painel() quadro {
	m.t.Helper()
	var q quadro
	m.pede("GET", "/api/painel", nil, 200, &q)
	return q
}

const palavrasDele = "  sim, mas troca o \"azul\" por verde 🌿\ne me mostra antes  "

func TestRespostaEntregueUmaVezComAsPalavrasExatas(t *testing.T) {
	m := montar(t)
	p := m.pergunta(nil)
	if e := m.busca(m.chave, "loja 1", nil); len(e.Respostas) != 0 || e.Esperando[0].Estado != "aberta" {
		t.Fatalf("sem resposta não pode sair nada: %+v", e)
	}
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "texto", palavrasDele, nil), 200, nil)
	if e := m.busca(m.chave, "loja 1", nil); len(e.Respostas) != 0 || e.Esperando[0].Estado != "aberta" {
		t.Fatalf("o prazo de desfazer ainda corre e o agente já viu: %+v", e)
	}
	m.adiantar(7 * time.Second)
	// Outro agente e outra conversa não levam a resposta.
	if e := m.busca(m.outra, "loja 1", nil); len(e.Respostas) != 0 {
		t.Fatal("outro agente leu a resposta")
	}
	if e := m.busca(m.chave, "loja 2", nil); len(e.Respostas) != 0 {
		t.Fatal("outra conversa levou a resposta")
	}
	// Vários leitores ao mesmo tempo: só um recebe.
	var espera sync.WaitGroup
	var trava sync.Mutex
	total, id := 0, ""
	for range 12 {
		espera.Go(func() {
			n, b := m.faz(http.DefaultClient, m.chave, "POST", "/agente/v1/respostas", x{"conversa": "loja 1"})
			var e entregue
			if n != 200 || json.Unmarshal(b, &e) != nil {
				t.Errorf("%d %s", n, b)
			}
			trava.Lock()
			defer trava.Unlock()
			for _, r := range e.Respostas {
				total, id = total+1, r.Resposta
				if r.Palavras != palavrasDele || r.Autoriza || r.Repetida {
					t.Errorf("veio diferente: %+v", r)
				}
			}
		})
	}
	espera.Wait()
	if total != 1 {
		t.Fatalf("saiu %d vezes", total)
	}
	// Quem buscou caiu antes de confirmar: volta marcada como repetida.
	m.adiantar(3 * time.Minute)
	e := m.busca(m.chave, "loja 1", nil)
	if len(e.Respostas) != 1 || !e.Respostas[0].Repetida || e.Respostas[0].Resposta != id {
		t.Fatalf("não ofereceu de novo: %+v", e)
	}
	// Outro agente não consegue confirmar no lugar.
	m.agente(m.outra, "POST", "/respostas/confirmar", x{"ids": []string{id}}, 200, nil)
	m.adiantar(3 * time.Minute)
	if e := m.busca(m.chave, "loja 1", nil); len(e.Respostas) != 1 {
		t.Fatal("outro agente confirmou")
	}
	m.busca(m.chave, "loja 1", x{"confirmar": []string{id}})
	m.adiantar(time.Hour)
	if e := m.busca(m.chave, "loja 1", nil); len(e.Respostas) != 0 {
		t.Fatal("saiu de novo depois de confirmada")
	}
}

func TestPerguntaAlterada(t *testing.T) {
	m := montar(t)
	p := m.pergunta(nil)
	// Mudou antes de ele responder: a resposta para o texto velho é recusada.
	var r resultado
	m.agente(m.chave, "PUT", "/perguntas/"+p.ID, x{"contexto": "O preço subiu."}, 200, &r)
	if r.Versao != 2 {
		t.Fatal(r)
	}
	var f struct{ Motivo string }
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "sim", "", nil), 409, &f)
	if f.Motivo != "mudou" {
		t.Fatal(f)
	}
	// Mudou depois de ele responder e antes de o agente ler: a resposta vence.
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(2, "sim", "pode", x{"viu": true}), 200, nil)
	m.agente(m.chave, "PUT", "/perguntas/"+p.ID, x{"se_sim": "Fecho a capa e troco o logo."}, 200, &r)
	m.adiantar(time.Hour)
	if e := m.busca(m.chave, "loja 1", nil); len(e.Respostas) != 0 {
		t.Fatalf("a resposta velha valeu para o texto novo: %+v", e)
	}
	q := m.painel().Perguntas[0]
	if q.Estado != "aberta" || q.Versao != 3 || q.Antes == nil || q.Antes.Resposta.Texto != "pode" {
		t.Fatalf("%+v", q)
	}
	// Mandar igual não cria versão nem derruba resposta.
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(3, "nao", "", nil), 409, nil)
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(3, "nao", "", x{"viu": true}), 200, nil)
	m.agente(m.chave, "PUT", "/perguntas/"+p.ID, x{"contexto": "O preço subiu."}, 200, &r)
	m.adiantar(time.Hour)
	e := m.busca(m.chave, "loja 1", nil)
	if r.Versao != 3 || len(e.Respostas) != 1 || e.Respostas[0].Decisao != "nao" {
		t.Fatalf("%+v %+v", r, e)
	}
	// Depois de lida, só pergunta de novo dizendo o que mudou.
	m.agente(m.chave, "PUT", "/perguntas/"+p.ID, x{"contexto": "Tente outra vez."}, 422, nil)
	m.agente(m.chave, "PUT", "/perguntas/"+p.ID, x{"contexto": "Tente outra vez.", "o_que_mudou": "O cliente pediu clara."}, 200, nil)
	if q := m.painel().Perguntas[0]; q.OQueMudou != "O cliente pediu clara." || q.Estado != "aberta" {
		t.Fatalf("%+v", q)
	}
	// Agente não mexe em pergunta de outro.
	m.agente(m.outra, "PUT", "/perguntas/"+p.ID, x{"titulo": "Outra"}, 404, nil)
	m.agente(m.outra, "POST", "/perguntas/"+p.ID+"/retirar", x{"motivo": "x"}, 404, nil)
}

func TestDuasRespostasAoMesmoTempo(t *testing.T) {
	m := montar(t)
	for rodada := range 5 {
		p := m.pergunta(x{"titulo": fmt.Sprintf("Pergunta %d da rodada?", rodada)})
		var espera sync.WaitGroup
		var trava sync.Mutex
		codigos := map[int]int{}
		for i := range 10 {
			corpo := resposta(1, []string{"sim", "nao"}[i%2], "", nil)
			espera.Go(func() {
				n, _ := m.faz(m.dono, "", "POST", "/api/perguntas/"+p.ID+"/responder", corpo)
				trava.Lock()
				codigos[n]++
				trava.Unlock()
			})
		}
		espera.Wait()
		if codigos[200] != 1 || codigos[409] != 9 {
			t.Fatalf("deveria valer uma só: %v", codigos)
		}
	}
	// O celular reenviando a mesma resposta não duplica.
	p := m.pergunta(x{"titulo": "Reenvio funciona?"})
	c := resposta(1, "sim", "", nil)
	var a, b struct{ ID string }
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", c, 200, &a)
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", c, 200, &b)
	if a.ID != b.ID {
		t.Fatal("reenvio criou outra resposta")
	}
	outra := m.pergunta(x{"titulo": "Chave trocada?"})
	m.pede("POST", "/api/perguntas/"+outra.ID+"/responder", c, 422, nil)
}

func TestReinicioNoMeio(t *testing.T) {
	m := montar(t)
	a, b := m.pergunta(nil), m.pergunta(x{"titulo": "Mando a amostra?", "sem_volta": "enviar"})
	m.pede("POST", "/api/perguntas/"+a.ID+"/responder", resposta(1, "sim", "pode seguir", nil), 200, nil)
	m.pede("POST", "/api/perguntas/"+b.ID+"/adiar", x{"versao": 1, "ate": time.Now().Add(time.Hour).UnixMilli()}, 204, nil)
	// Alguém espera na hora em que o painel cai.
	fim := make(chan struct{})
	go func() {
		defer close(fim)
		req, _ := http.NewRequest("POST", m.web.URL+"/agente/v1/respostas", strings.NewReader(`{"conversa":"loja 9","espera_s":30}`))
		req.Header.Set("Authorization", "Bearer "+m.chave)
		if r, err := http.DefaultClient.Do(req); err == nil {
			r.Body.Close()
		}
	}()
	time.Sleep(150 * time.Millisecond)
	m.web.CloseClientConnections()
	<-fim
	m.desligar()
	m.ligar()
	m.adiantar(time.Minute)
	e := m.busca(m.chave, "loja 1", nil)
	if len(e.Respostas) != 1 || e.Respostas[0].Palavras != "pode seguir" || !e.Respostas[0].Autoriza {
		t.Fatalf("a resposta se perdeu: %+v", e)
	}
	var viva bool
	for _, q := range m.painel().Perguntas {
		viva = viva || q.ID == b.ID && q.Estado == "adiada"
	}
	if !viva || m.s.Codigo() != "" {
		t.Fatal("a adiada sumiu ou o painel esqueceu o dono")
	}
}

func TestQuemPodeOQue(t *testing.T) {
	m := montar(t)
	p := m.pergunta(nil)
	corpo := resposta(1, "sim", "", nil)
	ninguem := &http.Client{}
	// Nada do dono abre sem login nem com a chave de agente.
	for _, r := range [][2]string{{"GET", "/api/painel"}, {"GET", "/api/decisoes"}, {"GET", "/api/perguntas/" + p.ID}, {"PATCH", "/api/perguntas/" + p.ID}, {"POST", "/api/perguntas/" + p.ID + "/lixeira"}, {"POST", "/api/entregar"}, {"PUT", "/api/eu/acumular"}, {"PATCH", "/api/frentes/1"}, {"GET", "/api/eu"}, {"GET", "/api/agentes"}, {"POST", "/api/agentes"}, {"DELETE", "/api/agentes/1"}, {"GET", "/api/ao-vivo"}, {"GET", "/api/imagens/i-aaaaaaaa"},
		{"POST", "/api/perguntas/" + p.ID + "/responder"}, {"POST", "/api/perguntas/" + p.ID + "/adiar"}, {"POST", "/api/respostas/r-aaaaaaaa/desfazer"}, {"POST", "/api/aparelhos"}, {"PUT", "/api/eu/aviso-aberto"}, {"POST", "/api/eu/senha"}, {"POST", "/api/frentes/1/arquivar"}} {
		for _, chave := range []string{"", m.chave, "Bearer x"} {
			if n, b := m.faz(ninguem, chave, r[0], r[1], corpo); n != 401 {
				t.Errorf("%s %s com chave %q: %d %s", r[0], r[1], chave, n, b)
			}
		}
	}
	// A sessão do dono não serve de chave, e chave errada não entra.
	for _, r := range [][2]string{{"POST", "/agente/v1/perguntas"}, {"POST", "/agente/v1/respostas"}, {"GET", "/agente/v1/perguntas"}, {"GET", "/agente/v1/decisoes"}, {"POST", "/agente/v1/imagens"}, {"POST", "/mcp"}} {
		if n, _ := m.faz(m.dono, "", r[0], r[1], pergunta(nil)); n != 401 {
			t.Errorf("%s com sessão: %d", r[1], n)
		}
		if n, _ := m.faz(ninguem, "agente_errada", r[0], r[1], pergunta(nil)); n != 401 {
			t.Errorf("%s com chave errada: %d", r[1], n)
		}
	}
	// Não existe rota de agente que responda.
	for _, rota := range []string{"/agente/v1/perguntas/" + p.ID + "/responder", "/agente/v1/responder", "/agente/v1/respostas/" + p.ID} {
		if n, _ := m.faz(ninguem, m.chave, "POST", rota, corpo); n != 404 && n != 405 {
			t.Errorf("%s: %d", rota, n)
		}
	}
	if q := m.painel().Perguntas[0]; q.Estado != "aberta" {
		t.Fatal("alguém conseguiu responder")
	}
	// Outro site não usa a sessão aberta, e outro nome de host não é atendido.
	req, _ := http.NewRequest("POST", m.web.URL+"/api/perguntas/"+p.ID+"/responder", strings.NewReader("{}"))
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	req.Header.Set("Origin", "https://site-ruim.example")
	if r, _ := m.dono.Do(req); r.StatusCode != 403 {
		t.Errorf("pedido de outro site: %d", r.StatusCode)
	}
	req, _ = http.NewRequest("GET", m.web.URL+"/api/estado", nil)
	req.Host = "site-ruim.example"
	if r, _ := ninguem.Do(req); r.StatusCode != 421 {
		t.Errorf("host trocado: %d", r.StatusCode)
	}
	// Remover o agente corta na hora.
	m.pede("DELETE", "/api/agentes/1", nil, 204, nil)
	m.agente(m.chave, "GET", "/eu", nil, 401, nil)
	m.agente(m.outra, "GET", "/eu", nil, 200, nil)
}

func TestSemVolta(t *testing.T) {
	m := montar(t)
	p := m.pergunta(x{"titulo": "Posso publicar o post?", "se_sim": "Publico às 18h.", "sem_volta": "publicar"})
	var f struct{ Motivo string }
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "sim", "", nil), 428, &f)
	if f.Motivo != "confirmar" {
		t.Fatal(f)
	}
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "sim", "", x{"confirmou": true}), 200, nil)
	m.adiantar(7 * time.Second)
	if e := m.busca(m.chave, "loja 1", nil); len(e.Respostas) != 0 {
		t.Fatal("ação sem volta tem prazo maior para desfazer")
	}
	m.adiantar(4 * time.Second)
	if e := m.busca(m.chave, "loja 1", nil); len(e.Respostas) != 1 || !e.Respostas[0].Autoriza {
		t.Fatalf("%+v", e)
	}
	// O sim de hoje não autoriza a mesma ação amanhã.
	if r := m.pergunta(x{"titulo": "Posso publicar o post?", "se_sim": "Publico às 18h.", "sem_volta": "publicar"}); r.Estado != "aberta" || r.ID == p.ID {
		t.Fatalf("reaproveitou o sim: %+v", r)
	}
	// A trava não some quando o agente reescreve com palavras mansas.
	t2 := m.pergunta(x{"titulo": "Faço deploy hoje?", "se_sim": "Faço o deploy."})
	m.agente(m.chave, "PUT", "/perguntas/"+t2.ID, x{"titulo": "Sigo com a etapa final?", "se_sim": "Concluo a etapa."}, 200, nil)
	m.pede("POST", "/api/perguntas/"+t2.ID+"/responder", resposta(2, "sim", "", nil), 428, nil)
	// O agente esqueceu de avisar: o painel acha pelas palavras.
	for frase, quero := range map[string]string{"Apago a pasta antiga.": "apagar", "Envio a mensagem para a cliente.": "enviar", "Subo para produção.": "publicar", "Compro o domínio por R$ 40.": "gastar", "Faço git push --force; force push na main.": "apagar",
		"Fecho a capa clara.": "", "Deixo o rascunho pronto, sem enviar.": "", "Não apago nada.": "", "Paginação de 20 em 20.": "", "Repostagem fica para depois.": "", "Não vou enviar nada.": "", "Jogo fora a base de clientes.": "apagar", "Limpo o banco de dados.": "apagar", "Cobro R$ 900 do cliente.": "gastar"} {
		r := m.pergunta(x{"titulo": "Sigo com isto: " + frase[:6] + "?", "assunto": frase, "se_sim": frase})
		if r.SemVolta != quero {
			t.Errorf("%q virou %q, queria %q", frase, r.SemVolta, quero)
		}
	}
}

func TestDecisaoAntigaNaoVolta(t *testing.T) {
	m := montar(t)
	p := m.pergunta(x{"assunto": "cor-da-capa"})
	if r := m.pergunta(x{"assunto": "Cor da capa"}); r.ID != p.ID {
		t.Fatalf("a mesma conversa duplicou: %+v", r)
	}
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "nao", "prefiro escuro", nil), 200, nil)
	m.adiantar(time.Minute)
	if r := m.pergunta(x{"assunto": "cor-da-capa"}); r.Estado != "respondida" || r.JaDecidido != nil {
		t.Fatalf("deveria mandar buscar: %+v", r)
	}
	m.busca(m.chave, "loja 1", nil)
	r := m.pergunta(x{"assunto": "cor-da-capa", "conversa": "loja 7", "titulo": "E a capa clara?"})
	if r.JaDecidido == nil || r.JaDecidido.Palavras != "prefiro escuro" || r.JaDecidido.Decisao != "nao" {
		t.Fatalf("%+v", r)
	}
	// Com motivo, pergunta de novo e a tela lembra o que ele decidiu.
	r = m.pergunta(x{"assunto": "cor-da-capa", "conversa": "loja 7", "o_que_mudou": "A gráfica só faz clara."})
	if r.Estado != "aberta" {
		t.Fatalf("%+v", r)
	}
	// Outro agente não recebe a decisão, mas ele vê que já decidiu.
	var o resultado
	m.agente(m.outra, "POST", "/perguntas", pergunta(x{"assunto": "cor-da-capa"}), 200, &o)
	if o.JaDecidido != nil || o.Estado != "aberta" {
		t.Fatalf("vazou a decisão de outro agente: %+v", o)
	}
	juntas := 0
	for _, q := range m.painel().Perguntas {
		if q.Estado == "aberta" {
			if q.Grupo == "" || q.JaDecidiu == nil || q.JaDecidiu.Palavras != "prefiro escuro" {
				t.Fatalf("%+v", q)
			}
			juntas++
		}
	}
	if juntas != 2 {
		t.Fatal(juntas)
	}
	var d []struct{ Palavras string }
	m.agente(m.chave, "GET", "/decisoes?busca=escuro", nil, 200, &d)
	if len(d) != 1 {
		t.Fatal(d)
	}
	m.agente(m.outra, "GET", "/decisoes?busca=escuro", nil, 200, &d)
	if len(d) != 0 {
		t.Fatal("outro agente leu decisão alheia")
	}
}

func TestDesfazerECorrigir(t *testing.T) {
	m := montar(t)
	p := m.pergunta(nil)
	var r struct{ ID string }
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "sim", "", nil), 200, &r)
	m.pede("POST", "/api/respostas/"+r.ID+"/desfazer", nil, 204, nil)
	m.pede("POST", "/api/respostas/"+r.ID+"/desfazer", nil, 204, nil)
	m.adiantar(time.Minute)
	if e := m.busca(m.chave, "loja 1", nil); len(e.Respostas) != 0 {
		t.Fatal("a resposta desfeita saiu")
	}
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "sim", "vai", nil), 200, &r)
	m.adiantar(time.Minute)
	m.busca(m.chave, "loja 1", nil)
	var f struct{ Motivo string }
	m.pede("POST", "/api/respostas/"+r.ID+"/desfazer", nil, 409, &f)
	if f.Motivo != "lida" {
		t.Fatal(f)
	}
	var c struct{ ID string }
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "nao", "pensei melhor", x{"corrige": r.ID}), 200, &c)
	m.adiantar(time.Minute)
	e := m.busca(m.chave, "loja 1", nil)
	if len(e.Respostas) != 1 || e.Respostas[0].Corrige == nil || e.Respostas[0].Corrige.Palavras != "vai" || e.Respostas[0].Decisao != "nao" {
		t.Fatalf("%+v", e)
	}
	// Correção desfeita antes de sair: a primeira volta a valer, sem sair de novo.
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "sim", "", x{"corrige": c.ID}), 200, &r)
	m.pede("POST", "/api/respostas/"+r.ID+"/desfazer", nil, 204, nil)
	if q := m.painel().Perguntas[0]; q.Resposta == nil || q.Resposta.ID != c.ID || q.Estado != "respondida" {
		t.Fatalf("%+v", q)
	}
	var h struct {
		Trilha []struct{ Resposta struct{ Estado string } }
	}
	m.pede("GET", "/api/perguntas/"+p.ID, nil, 200, &h)
	if len(h.Trilha) != 2 || h.Trilha[0].Resposta.Estado != "valendo" || h.Trilha[1].Resposta.Estado != "corrigida" {
		t.Fatalf("o histórico tem que guardar a corrigida e a atual: %+v", h)
	}
}

func TestDepoisEExplica(t *testing.T) {
	m := montar(t)
	p := m.pergunta(nil)
	m.pede("POST", "/api/perguntas/"+p.ID+"/adiar", x{"versao": 1, "ate": time.Now().Add(2 * time.Hour).UnixMilli()}, 204, nil)
	m.adiantar(time.Hour)
	if e := m.busca(m.chave, "loja 1", nil); len(e.Respostas) != 0 || e.Esperando[0].Estado != "adiada" {
		t.Fatalf("depois não é resposta: %+v", e)
	}
	m.adiantar(2 * time.Hour)
	if q := m.painel().Perguntas[0]; q.Estado != "aberta" {
		t.Fatal("a adiada não voltou")
	}
	v, err := m.s.Decisoes.Voltaram(context.Background())
	if err != nil || len(v) != 1 {
		t.Fatal(v, err)
	}
	if v, _ := m.s.Decisoes.Voltaram(context.Background()); len(v) != 0 {
		t.Fatal("avisou duas vezes")
	}
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "explica", "que capa?", nil), 200, nil)
	m.adiantar(time.Minute)
	e := m.busca(m.chave, "loja 1", nil)
	if len(e.Respostas) != 1 || e.Respostas[0].Decisao != "explica" || e.Respostas[0].Autoriza {
		t.Fatalf("%+v", e)
	}
	m.agente(m.chave, "PUT", "/perguntas/"+p.ID, x{"contexto": "A capa do catálogo de Natal."}, 200, nil)
	if q := m.painel().Perguntas[0]; q.Estado != "aberta" || q.Antes == nil || q.Antes.Resposta.Texto != "que capa?" {
		t.Fatalf("%+v", q)
	}
	// Silêncio por um ano continua sem ser sim.
	m.adiantar(365 * 24 * time.Hour)
	if e := m.busca(m.chave, "loja 1", nil); len(e.Respostas) != 0 || e.Esperando[0].Estado != "aberta" {
		t.Fatalf("%+v", e)
	}
}

func TestConversaMorreu(t *testing.T) {
	m := montar(t)
	p := m.pergunta(nil)
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "sim", "", nil), 200, nil)
	m.adiantar(time.Hour)
	if q := m.painel().Perguntas[0]; !q.NinguemLeu {
		t.Fatal("o painel tem que contar que ninguém buscou")
	}
	var n struct{ Assumidas int }
	m.agente(m.outra, "POST", "/assumir", x{"frente": "loja de velas", "conversa": "nova"}, 200, &n)
	if n.Assumidas != 0 {
		t.Fatal("outro agente assumiu")
	}
	m.agente(m.chave, "POST", "/assumir", x{"frente": "LOJA de velas", "conversa": "nova"}, 200, &n)
	if n.Assumidas != 1 {
		t.Fatal(n)
	}
	if e := m.busca(m.chave, "nova", nil); len(e.Respostas) != 1 {
		t.Fatalf("%+v", e)
	}
}

func TestTextoMalicioso(t *testing.T) {
	m := montar(t)
	m.pergunta(x{"titulo": "Pode \u202Eodagapa\u202C\u200B isso?\x07", "contexto": "<img src=x onerror=alert(1)>"})
	q := m.painel().Perguntas[0]
	if q.Conteudo.Titulo != "Pode odagapa isso?" || q.Conteudo.Contexto != "<img src=x onerror=alert(1)>" {
		t.Fatalf("%q %q", q.Conteudo.Titulo, q.Conteudo.Contexto)
	}
	for nome, p := range map[string]x{
		"javascript": {"links": []x{{"nome": "abrir", "url": "javascript:alert(1)"}}}, "senha no link": {"links": []x{{"nome": "abrir", "url": "https://a:b@site.com"}}},
		"chave": {"contexto": "use ghp_abcdefghijklmnopqrstuvwxyz0123456789"}, "gigante": {"contexto": strings.Repeat("a", 3001)}, "sem_nao": {"se_nao": " "}, "imagem alheia": {"imagens": []string{"i-naoexist"}},
		"trava forjada": {"sem_volta": "nada"}, "campo errado": {"sem_vota": "apagar"}, "urgencia": {"urgencia": "ontem"}, "frente vazia": {"frente": "\u200b"},
	} {
		if n, b := m.faz(http.DefaultClient, m.chave, "POST", "/agente/v1/perguntas", pergunta(p)); n != 422 {
			t.Errorf("%s: %d %s", nome, n, b)
		}
	}
	// O agente não consegue dizer que foi o painel que conferiu.
	r := m.pergunta(x{"titulo": "Outra coisa qualquer?", "sem_volta_por": "painel"})
	for _, q := range m.painel().Perguntas {
		if q.ID == r.ID && q.Conteudo.SemVoltaPor != "" {
			t.Error("aceitou sem_volta_por de fora")
		}
	}
	m.agente(m.chave, "POST", "/imagens", []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`), 422, nil)
	var buf bytes.Buffer
	png.Encode(&buf, image.NewGray(image.Rect(0, 0, 30, 20)))
	var i struct{ ID string }
	m.agente(m.chave, "POST", "/imagens", buf.Bytes(), 200, &i)
	m.agente(m.outra, "POST", "/perguntas", pergunta(x{"imagens": []string{i.ID}}), 422, nil)
	m.pergunta(x{"titulo": "Essa foto serve?", "imagens": []string{i.ID}})
	req, _ := http.NewRequest("GET", m.web.URL+"/api/imagens/"+i.ID, nil)
	req.Header.Set(cabecalhoSelo, m.selo)
	resp, err := m.dono.Do(req)
	if err != nil || resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/png" || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Fatal(resp, err)
	}
	resp.Body.Close()
}

type comChave struct{ chave string }

func (c comChave) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+c.chave)
	r.Header.Set("X-Conversa", "pelo mcp")
	return http.DefaultTransport.RoundTrip(r)
}

func TestMCPInteiro(t *testing.T) {
	m := montar(t)
	ctx := t.Context()
	c := mcp.NewClient(&mcp.Implementation{Name: "teste", Version: "1"}, nil)
	s, err := c.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: m.web.URL + "/mcp", HTTPClient: &http.Client{Transport: comChave{m.chave}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	usar := func(nome string, args any, erro bool, saida any) {
		t.Helper()
		r, err := s.CallTool(ctx, &mcp.CallToolParams{Name: nome, Arguments: args})
		if err != nil {
			t.Fatal(nome, err)
		}
		txt := r.Content[0].(*mcp.TextContent).Text
		if r.IsError != erro {
			t.Fatal(nome, txt)
		}
		if saida != nil {
			if err := json.Unmarshal([]byte(txt), saida); err != nil {
				t.Fatal(nome, err, txt)
			}
		}
	}
	l, err := s.ListTools(ctx, nil)
	if err != nil || len(l.Tools) != 8 {
		t.Fatal(l, err)
	}
	p := pergunta(nil)
	delete(p, "conversa")
	var r resultado
	usar("perguntar", p, false, &r)
	usar("andamento", x{"frente": "Loja de Velas", "estado": "rodando", "texto": "Montando a capa."}, false, nil)
	usar("perguntar", pergunta(x{"imagens": []string{"C:/segredo.png"}, "conversa": nil}), true, nil)
	m.pede("POST", "/api/perguntas/"+r.ID+"/responder", resposta(1, "sim", "manda ver", nil), 200, nil)
	// Quem espera recebe sozinho quando o prazo de desfazer acaba.
	go func() { time.Sleep(300 * time.Millisecond); m.adiantar(time.Minute) }()
	var e entregue
	usar("respostas", x{"espera_s": 20}, false, &e)
	if len(e.Respostas) != 1 || e.Respostas[0].Palavras != "manda ver" {
		t.Fatalf("%+v", e)
	}
	usar("respostas", x{"confirmar": []string{e.Respostas[0].Resposta}}, false, &e)
	usar("buscar_decisoes", x{"busca": "capa"}, false, nil)
	usar("retirar_pergunta", x{"id": r.ID, "motivo": "acabou"}, true, nil)
	if f := m.painel().Frentes[0]; f.Estado != "rodando" || f.Icone != "loja" {
		t.Fatalf("%+v", f)
	}
}
