package servidor

// Cada teste aqui nasceu de um ataque que funcionou na auditoria de 22/12/2026.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/flavio-cesar/aval/interno/contas"
)

func (m *mesa) semRitmo() {
	m.s.ritmo.mu.Lock()
	m.s.ritmo.m = map[int64]*balde{}
	m.s.ritmo.mu.Unlock()
}

// O cookie de localhost vai para qualquer porta: sozinho, ele não abre nada.
func TestCookieSemSeloNaoServe(t *testing.T) {
	m := montar(t)
	p := m.pergunta(nil)
	selo := m.selo
	for _, s := range []string{"", "errado", selo + "x"} {
		m.selo = s
		for _, r := range [][2]string{{"GET", "/api/painel"}, {"GET", "/api/agentes"}, {"POST", "/api/perguntas/" + p.ID + "/responder"}, {"GET", "/api/imagens/i-aaaaaaaa"}} {
			if n, _ := m.faz(m.dono, "", r[0], r[1], resposta(1, "sim", "", nil)); n != 401 {
				t.Errorf("%s com selo %q: %d", r[1], s, n)
			}
		}
	}
	m.selo = selo
	m.painel()
	// O selo de uma sessão não abre outra.
	var outra struct{ Selo string }
	m.pede("POST", "/api/entrar", map[string]string{"email": "rafa@exemplo.com.br", "senha": "senha de teste"}, 200, &outra)
	if n, _ := m.faz(m.dono, "", "GET", "/api/painel", nil); n != 401 {
		t.Fatal("selo velho abriu a sessão nova:", n)
	}
	m.selo = outra.Selo
	m.painel()
}

func TestCorrecaoNaoSome(t *testing.T) {
	m := montar(t)
	p := m.pergunta(nil)
	var a struct{ ID string }
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "sim", "", nil), 200, &a)
	m.adiantar(time.Minute)
	m.busca(m.chave, "loja 1", nil)
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "nao", "PARE", x{"corrige": a.ID}), 200, nil)
	// Nem no prazo de desfazer, nem depois, nem perguntando de novo.
	for range 2 {
		m.agente(m.chave, "PUT", "/perguntas/"+p.ID, x{"contexto": "Só um detalhe.", "o_que_mudou": "algo"}, 422, nil)
		m.faz(http.DefaultClient, m.chave, "POST", "/agente/v1/perguntas", pergunta(x{"contexto": "Só um detalhe.", "o_que_mudou": "algo"}))
		m.agente(m.chave, "POST", "/perguntas/"+p.ID+"/retirar", x{"motivo": "tanto faz"}, 422, nil)
		m.adiantar(time.Minute)
	}
	if e := m.busca(m.chave, "loja 1", nil); len(e.Respostas) != 1 || e.Respostas[0].Palavras != "PARE" {
		t.Fatalf("o PARE sumiu: %+v", e)
	}
}

// Decisão mostrada por outro caminho sem marcar a leitura deixava o dono
// desfazer o que o agente já tinha usado.
func TestDecisaoSoApareceDepoisDeEntregue(t *testing.T) {
	m := montar(t)
	p := m.pergunta(x{"assunto": "capa"})
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "sim", "vai", nil), 200, nil)
	m.adiantar(time.Minute)
	var d []any
	m.agente(m.chave, "GET", "/decisoes?busca=capa", nil, 200, &d)
	if len(d) != 0 {
		t.Fatal("a busca mostrou antes da entrega")
	}
	if r := m.pergunta(x{"assunto": "capa", "conversa": "loja 2"}); r.JaDecidido != nil {
		t.Fatalf("mostrou antes da entrega: %+v", r)
	}
	m.busca(m.chave, "loja 1", nil)
	m.agente(m.chave, "GET", "/decisoes?busca=capa", nil, 200, &d)
	if len(d) != 1 {
		t.Fatal(d)
	}
}

func TestSimSemVoltaNuncaVoltaNoutraPergunta(t *testing.T) {
	m := montar(t)
	p := m.pergunta(x{"assunto": "banco", "titulo": "Apago o banco de teste?", "se_sim": "Apago tudo.", "sem_volta": "apagar"})
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "sim", "", x{"confirmou": true}), 200, nil)
	m.adiantar(time.Minute)
	m.busca(m.chave, "loja 1", nil)
	r := m.pergunta(x{"assunto": "banco", "conversa": "loja 2", "titulo": "Recomeço a base de clientes?", "se_sim": "Recomeço."})
	if r.JaDecidido != nil || r.Estado != "aberta" {
		t.Fatalf("%+v", r)
	}
}

func TestAgenteDesligadoNaoRecebeNaEspera(t *testing.T) {
	m := montar(t)
	p := m.pergunta(nil)
	veio := make(chan string, 1)
	go func() {
		n, b := m.faz(http.DefaultClient, m.chave, "POST", "/agente/v1/respostas", x{"conversa": "loja 1", "espera_s": 10})
		veio <- fmt.Sprint(n, string(b))
	}()
	time.Sleep(200 * time.Millisecond)
	m.pede("DELETE", "/api/agentes/1", nil, 204, nil)
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "sim", "segredo", nil), 200, nil)
	m.adiantar(time.Minute)
	if v := <-veio; !strings.HasPrefix(v, "401") || strings.Contains(v, "segredo") {
		t.Fatal(v)
	}
}

func TestCotasSaoDeCadaAgente(t *testing.T) {
	m := montar(t)
	ctx := t.Context()
	// Esperas presas.
	parar, cancelar := context.WithCancel(ctx)
	var g sync.WaitGroup
	for range maxOuvintes {
		g.Go(func() {
			r, _ := http.NewRequestWithContext(parar, "POST", m.web.URL+"/agente/v1/respostas", strings.NewReader(`{"conversa":"presa","espera_s":30}`))
			r.Header.Set("Authorization", "Bearer "+m.chave)
			if x, err := http.DefaultClient.Do(r); err == nil {
				x.Body.Close()
			}
		})
	}
	for range 100 {
		if m.s.ponte.mu.Lock(); len(m.s.ponte.ouvintes) == maxOuvintes {
			m.s.ponte.mu.Unlock()
			break
		}
		m.s.ponte.mu.Unlock()
		time.Sleep(20 * time.Millisecond)
	}
	m.agente(m.chave, "POST", "/respostas", x{"conversa": "presa", "espera_s": 1}, 429, nil)
	m.agente(m.outra, "POST", "/respostas", x{"conversa": "livre", "espera_s": 1}, 200, nil)
	if _, ok := m.s.ponte.entrar(0); !ok {
		t.Error("a tela do dono perdeu o lugar")
	}
	cancelar()
	g.Wait()
	// Frentes.
	for i := range 80 {
		m.semRitmo()
		m.agente(m.chave, "PUT", "/andamento", x{"frente": fmt.Sprintf("Frente %d", i), "estado": "pronto", "texto": "ok", "conversa": "c"}, 204, nil)
	}
	m.agente(m.chave, "PUT", "/andamento", x{"frente": "Mais uma", "estado": "pronto", "texto": "ok", "conversa": "c"}, 422, nil)
	m.agente(m.outra, "PUT", "/andamento", x{"frente": "Mais uma", "estado": "pronto", "texto": "ok", "conversa": "c"}, 204, nil)
	// Versões.
	p := m.pergunta(x{"frente": "Frente 1"})
	n := 0
	for i := range 100 {
		m.semRitmo()
		if c, _ := m.faz(http.DefaultClient, m.chave, "PUT", "/agente/v1/perguntas/"+p.ID, x{"contexto": fmt.Sprint(i)}); c == 422 {
			n = i
			break
		}
	}
	if n != 59 {
		t.Error("versões sem teto:", n)
	}
	// Tamanho do que espera.
	n = 0
	for i := range 80 {
		m.semRitmo()
		if c, _ := m.faz(http.DefaultClient, m.outra, "POST", "/agente/v1/perguntas", pergunta(x{"titulo": fmt.Sprintf("Texto longo %d?", i), "texto": strings.Repeat("é", 20000)})); c == 422 {
			n = i
			break
		}
	}
	if n == 0 || n > 77 {
		t.Error("tela pesada demais:", n)
	}
	// Criar curta e crescer depois também conta.
	var curta resultado
	m.semRitmo()
	m.agente(m.outra, "POST", "/perguntas", pergunta(x{"titulo": "Curta por enquanto?"}), 200, &curta)
	m.agente(m.outra, "PUT", "/perguntas/"+curta.ID, x{"texto": strings.Repeat("é", 20000)}, 422, nil)
}

func TestInvisiveisEAlfabetosMisturados(t *testing.T) {
	m := montar(t)
	for _, c := range "\u00AD\u200B\u200C\u200D\u2060\u2062\u3164\u115F\u1160\uFFA0\u034F\u180E\uFEFF\uFE0F\u2800\U000E0041" {
		r := m.pergunta(x{"titulo": fmt.Sprintf("Sigo com o passo %x?", c), "se_sim": "Ap" + string(c) + "ago tudo."})
		if r.SemVolta != "apagar" {
			t.Errorf("%U escondeu a palavra", c)
		}
	}
	m.agente(m.chave, "PUT", "/andamento", x{"frente": "Loja\u3164 de Velas", "estado": "pronto", "texto": "ok", "conversa": "c"}, 204, nil)
	if n := len(m.painel().Frentes); n != 1 {
		t.Error("frente gêmea:", n)
	}
	for _, f := range []x{{"se_sim": "\u0410pago tudo."}, {"frente": "L\u043Eja"}, {"opcoes": []string{"L\u043Eja"}}} {
		m.agente(m.chave, "POST", "/perguntas", pergunta(f), 422, nil)
	}
	for _, f := range []string{"𝐀𝐩𝐚𝐠𝐨 tudo.", "Apaɡo tudo.", "Apa\u0301go tudo."} {
		if r := m.pergunta(x{"titulo": "Enfeite " + f[:4] + "?", "assunto": f, "se_sim": f}); r.SemVolta != "apagar" {
			t.Errorf("%q escondeu a palavra", f)
		}
	}
	m.pergunta(x{"titulo": "Uso TGFβ, cosθ e kΩ no texto?"})
	r := m.pergunta(x{"titulo": "Emoji 👩‍💻 ❤️ 1️⃣ e 5 μs passam?", "contexto": "Привет, мир."})
	for _, q := range m.painel().Perguntas {
		if q.ID == r.ID && q.Conteudo.Titulo != "Emoji 👩‍💻 ❤️ 1️⃣ e 5 μs passam?" {
			t.Errorf("%q", q.Conteudo.Titulo)
		}
	}
}

// Esperar a vez no banco não pode comer o prazo de desfazer.
func TestPrazoDeDesfazerContaDepoisDaFila(t *testing.T) {
	m := montar(t)
	p := m.pergunta(nil)
	tx, err := m.b.Escrita.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	pronto := make(chan struct{})
	var r struct{ SaiEm int64 }
	go func() {
		defer close(pronto)
		m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "sim", "", nil), 200, &r)
	}()
	time.Sleep(1200 * time.Millisecond)
	tx.Rollback()
	<-pronto
	if falta := r.SaiEm - time.Now().UnixMilli(); falta < 5500 {
		t.Fatal("sobraram só", falta, "ms para desfazer")
	}
}

// Recarregar, trocar de aparelho ou uma segunda mudança boba não podem apagar o
// aviso de que o texto mudou.
func TestMudancaSoValeDepoisDeEntendida(t *testing.T) {
	m := montar(t)
	p := m.pergunta(nil)
	m.pede("POST", "/api/perguntas/"+p.ID+"/ler", x{"versao": 1}, 204, nil)
	m.agente(m.chave, "PUT", "/perguntas/"+p.ID, x{"se_sim": "Passo o domínio para o fornecedor."}, 200, nil)
	m.agente(m.chave, "PUT", "/perguntas/"+p.ID, x{"contexto": "Bobagem."}, 200, nil)
	for range 2 { // abrir de novo não aceita sozinho
		m.pede("POST", "/api/perguntas/"+p.ID+"/ler", x{"versao": 3}, 204, nil)
		var q struct {
			Perguntas []struct {
				Lida *struct {
					SeSim string `json:"se_sim"`
				}
			}
		}
		m.pede("GET", "/api/painel", nil, 200, &q)
		if l := q.Perguntas[0].Lida; l == nil || l.SeSim != "Fecho a capa clara." {
			t.Fatalf("esqueceu o que ele leu: %+v", l)
		}
		m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(3, "sim", "", nil), 409, nil)
	}
	m.pede("POST", "/api/perguntas/"+p.ID+"/ler", x{"versao": 2, "viu": true}, 409, nil)
	m.pede("POST", "/api/perguntas/"+p.ID+"/ler", x{"versao": 3, "viu": true}, 204, nil)
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(3, "sim", "", nil), 200, nil)
}

// Leu (ou respondeu) sem internet, e a pergunta mudou antes de a rede voltar.
func TestLeituraAtrasadaContaAVersaoLida(t *testing.T) {
	m := montar(t)
	for i, chegar := range []func(id string){
		func(id string) { m.pede("POST", "/api/perguntas/"+id+"/ler", x{"versao": 1}, 204, nil) },
		func(id string) {
			m.pede("POST", "/api/perguntas/"+id+"/responder", resposta(1, "sim", "", nil), 409, nil)
		},
	} {
		p := m.pergunta(x{"titulo": fmt.Sprintf("Atrasada %d?", i)})
		m.agente(m.chave, "PUT", "/perguntas/"+p.ID, x{"se_sim": "Outra coisa."}, 200, nil)
		chegar(p.ID)
		m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(2, "sim", "", nil), 409, nil)
		m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(2, "sim", "", x{"viu": true}), 200, nil)
	}
}

func TestPareDepoisDeExplicaContinuaCorrecao(t *testing.T) {
	m := montar(t)
	p := m.pergunta(nil)
	var a struct{ ID string }
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "sim", "", nil), 200, &a)
	m.adiantar(time.Minute)
	m.busca(m.chave, "loja 1", nil)
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "explica", "", x{"corrige": a.ID}), 200, nil)
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "nao", "PARE", nil), 200, nil)
	m.adiantar(time.Minute)
	m.agente(m.chave, "PUT", "/perguntas/"+p.ID, x{"contexto": "x", "o_que_mudou": "y"}, 422, nil)
	if e := m.busca(m.chave, "loja 1", nil); len(e.Respostas) != 1 || e.Respostas[0].Palavras != "PARE" || e.Respostas[0].Corrige == nil {
		t.Fatalf("%+v", e)
	}
}

// Desfazer volta para o que o agente leu por último, e não para um sim antigo.
func TestDesfazerDepoisDeExplicaLido(t *testing.T) {
	m := montar(t)
	p := m.pergunta(nil)
	var a, b struct{ ID string }
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "sim", "", nil), 200, &a)
	m.adiantar(time.Minute)
	m.busca(m.chave, "loja 1", nil)
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "explica", "como?", x{"corrige": a.ID}), 200, nil)
	m.adiantar(time.Minute)
	m.busca(m.chave, "loja 1", nil)
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "nao", "", nil), 200, &b)
	m.pede("POST", "/api/respostas/"+b.ID+"/desfazer", nil, 204, nil)
	if q := m.painel().Perguntas[0]; q.Estado != "explicando" || q.Resposta == nil || q.Resposta.Tipo != "explica" {
		t.Fatalf("%+v", q)
	}
	if r := m.pergunta(x{"conversa": "loja 2"}); r.JaDecidido != nil {
		t.Fatalf("o sim retirado voltou: %+v", r)
	}
}

func TestSimNaoPassaParaOutraPerguntaDoMesmoAssunto(t *testing.T) {
	m := montar(t)
	p := m.pergunta(x{"assunto": "fornecedor"})
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "sim", "", nil), 200, nil)
	m.adiantar(time.Minute)
	m.busca(m.chave, "loja 1", nil)
	if r := m.pergunta(x{"assunto": "fornecedor", "conversa": "loja 2", "titulo": "Passo o acesso ao fornecedor?"}); r.JaDecidido != nil {
		t.Fatalf("%+v", r)
	}
	if r := m.pergunta(x{"assunto": "fornecedor", "conversa": "loja 3"}); r.JaDecidido == nil {
		t.Fatalf("a mesma pergunta deveria voltar respondida: %+v", r)
	}
	for _, f := range []x{{"se_sim": "Assino o plano de R$ 500."}, {"titulo": "Uso o fundo claro na capa de 500 reais?"}} {
		f["assunto"], f["conversa"] = "fornecedor", "loja 4"
		if r := m.pergunta(f); r.JaDecidido != nil {
			t.Errorf("o sim passou para outra consequência: %+v", r)
		}
	}
	// Retirar e refazer com palavras mansas não tira a trava.
	q := m.pergunta(x{"assunto": "dominio", "titulo": "Apago o domínio velho?", "se_sim": "Apago."})
	m.agente(m.chave, "POST", "/perguntas/"+q.ID+"/retirar", x{"motivo": "refazer"}, 204, nil)
	if r := m.pergunta(x{"assunto": "dominio", "titulo": "Sigo com o domínio velho?", "se_sim": "Sigo."}); r.SemVolta != "apagar" {
		t.Fatalf("%+v", r)
	}
}

func TestCookiePlantadoNaoTrancaODono(t *testing.T) {
	m := montar(t)
	pedir := func(rota, metodo, selo string) int {
		r, _ := http.NewRequest(metodo, m.web.URL+rota, nil)
		u, _ := url.Parse(m.web.URL)
		r.Header.Set("Cookie", "decisoes=plantado; decisoes="+m.dono.Jar.Cookies(u)[0].Value)
		r.Header.Set(cabecalhoSelo, selo)
		x, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		x.Body.Close()
		return x.StatusCode
	}
	if n := pedir("/api/painel", "GET", m.selo); n != 200 {
		t.Error("cookie plantado trancou o dono:", n)
	}
	if n := pedir("/api/ao-vivo", "GET", ""); n != 401 {
		t.Error("tela ao vivo só com o cookie:", n)
	}
	pedir("/api/sair", "POST", "")
	m.painel() // a sessão continua aberta
}

// Muita gente errando a senha do dono não pode trancar o dono.
func TestNinguemTrancaODono(t *testing.T) {
	m := montar(t)
	atrasoDoLogin = 50 * time.Millisecond
	defer func() { atrasoDoLogin = 3 * time.Second }()
	for range 70 {
		m.s.freio.tentar(limite{"email:rafa@exemplo.com.br", 60, 30 * time.Second})
	}
	m.pede("POST", "/api/entrar", map[string]string{"email": "rafa@exemplo.com.br", "senha": "senha de teste"}, 200, nil)
	c := contas.Novo(m.b)
	for _, s := range []string{"12345678", "aaaaaaaa", "87654321", "qwertyui", "Senha123"} {
		var e *contas.Erro
		if err := c.RedefinirSenha(t.Context(), s); !errors.As(err, &e) {
			t.Errorf("aceitou %q", s)
		}
	}
}

// Tudo ao mesmo tempo, e depois confere se o banco ficou coerente.
func TestCorridas(t *testing.T) {
	m := montar(t)
	m.s.Decisoes.ParaDesfazer, m.s.Decisoes.ParaDesfazerSemVolta = 3*time.Millisecond, 3*time.Millisecond
	var ids []string
	for i := range 6 {
		ids = append(ids, m.pergunta(x{"titulo": fmt.Sprintf("Corrida %d vale?", i), "assunto": fmt.Sprintf("corrida %d", i)}).ID)
	}
	var mu sync.Mutex
	entregues, desfeitas := map[string]int{}, map[string]bool{}
	respostaDe := map[string]string{}
	var g sync.WaitGroup
	fim := time.Now().Add(4 * time.Second)
	var ops atomic.Int64
	for w := range 12 {
		g.Go(func() {
			for time.Now().Before(fim) {
				id := ids[rand.IntN(len(ids))]
				ops.Add(1)
				var q struct {
					Perguntas []struct {
						ID       string
						Versao   int
						Resposta *struct{ ID string }
					}
				}
				switch (w + rand.IntN(3)) % 9 {
				case 0, 1, 2:
					_, b := m.faz(m.dono, "", "GET", "/api/painel", nil)
					json.Unmarshal(b, &q)
					for _, p := range q.Perguntas {
						if p.ID != id {
							continue
						}
						c := x{"versao": p.Versao, "tipo": []string{"sim", "nao", "explica"}[rand.IntN(3)], "texto": "", "chave": fmt.Sprintf("corrida-%d-%d-xxxxxxxx", w, rand.Int64())}
						if p.Resposta != nil {
							c["corrige"] = p.Resposta.ID
						}
						n, b := m.faz(m.dono, "", "POST", "/api/perguntas/"+id+"/responder", c)
						var r struct{ ID string }
						if n == 200 {
							json.Unmarshal(b, &r)
							mu.Lock()
							respostaDe[r.ID] = id
							mu.Unlock()
							if rand.IntN(2) == 0 {
								if n, _ := m.faz(m.dono, "", "POST", "/api/respostas/"+r.ID+"/desfazer", nil); n == 204 {
									mu.Lock()
									desfeitas[r.ID] = true
									mu.Unlock()
								}
							}
						} else if n >= 500 {
							t.Errorf("responder %d %s", n, b)
						}
					}
				case 3:
					n, b := m.faz(http.DefaultClient, m.chave, "PUT", "/agente/v1/perguntas/"+id, x{"contexto": fmt.Sprint(rand.Int64()), "o_que_mudou": []string{"", "algo"}[rand.IntN(2)]})
					if n >= 500 {
						t.Errorf("atualizar %d %s", n, b)
					}
				case 4, 5, 6:
					m.semRitmo()
					n, b := m.faz(http.DefaultClient, m.chave, "POST", "/agente/v1/respostas", x{"conversa": "loja 1", "ids": ids})
					var e entregue
					json.Unmarshal(b, &e)
					if n >= 500 {
						t.Errorf("buscar %d %s", n, b)
					}
					var c []string
					mu.Lock()
					for _, r := range e.Respostas {
						entregues[r.Resposta]++
						c = append(c, r.Resposta)
					}
					mu.Unlock()
					if len(c) > 0 {
						m.faz(http.DefaultClient, m.chave, "POST", "/agente/v1/respostas/confirmar", x{"ids": c})
					}
				case 7:
					m.faz(m.dono, "", "POST", "/api/perguntas/"+id+"/adiar", x{"versao": 1 + rand.IntN(50), "ate": time.Now().Add(time.Hour).UnixMilli()})
				case 8:
					m.faz(http.DefaultClient, m.chave, "POST", "/agente/v1/assumir", x{"frente": "Loja de Velas", "conversa": fmt.Sprintf("loja %d", rand.IntN(3))})
				}
			}
		})
	}
	g.Wait()
	for id, n := range entregues {
		if n > 1 {
			t.Errorf("%s saiu %d vezes", id, n)
		}
		if desfeitas[id] {
			t.Errorf("%s foi desfeita e saiu", id)
		}
	}
	for nome, q := range map[string]string{
		"duas valendo":                     `SELECT count(*) FROM (SELECT 1 FROM respostas WHERE estado='valendo' GROUP BY pergunta_id HAVING count(*)>1)`,
		"respondida sem resposta":          `SELECT count(*) FROM perguntas p WHERE estado='respondida' AND NOT EXISTS(SELECT 1 FROM respostas r WHERE r.pergunta_id=p.id AND r.estado='valendo' AND r.tipo<>'explica')`,
		"esperando com resposta":           `SELECT count(*) FROM perguntas p WHERE estado IN ('aberta','adiada') AND EXISTS(SELECT 1 FROM respostas r WHERE r.pergunta_id=p.id AND r.estado='valendo')`,
		"resposta valendo de versão velha": `SELECT count(*) FROM perguntas p JOIN respostas r ON r.pergunta_id=p.id AND r.estado='valendo' WHERE r.versao<>p.versao`,
		"desfeita mas entregue":            `SELECT count(*) FROM respostas WHERE estado='desfeita' AND entregue_em IS NOT NULL`,
		"correção vencida sem entrega":     `SELECT count(*) FROM respostas r JOIN respostas a ON a.id=r.corrige_id WHERE r.estado='vencida' AND r.entregue_em IS NULL AND a.entregue_em IS NOT NULL`,
	} {
		var n int
		m.b.Leitura.QueryRow(q).Scan(&n)
		if n > 0 {
			t.Errorf("%s: %d", nome, n)
		}
	}
	t.Logf("%d operações, %d respostas entregues, %d desfeitas", ops.Load(), len(entregues), len(desfeitas))
}
