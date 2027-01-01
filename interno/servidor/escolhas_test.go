package servidor

import (
	"fmt"
	"testing"
	"time"
)

type entregaRica struct {
	Respostas []struct {
		Decisao, Palavras string
		Escolhidas        []string
		TextoFinal        string `json:"texto_final"`
		Autoriza          bool
		SemVolta          string `json:"sem_volta"`
	}
}

func (m *mesa) rica(mais x) entregaRica {
	m.t.Helper()
	c := x{"conversa": "loja 1"}
	for k, v := range mais {
		c[k] = v
	}
	var e entregaRica
	m.agente(m.chave, "POST", "/respostas", c, 200, &e)
	return e
}

func escolha(tipo string, mais x) x {
	p := x{"tipo": tipo, "se_sim": "", "se_nao": "", "titulo": "Qual caminho?", "decisao": "Escolher por onde começar.",
		"opcoes": []any{"Site", x{"nome": "Loja", "explica": "Abro a loja em janeiro.", "recomendada": true}, x{"nome": "Tudo fora", "explica": "Apago os dois projetos."}, "Quarta", "Quinta"}}
	for k, v := range mais {
		p[k] = v
	}
	return p
}

func TestEscolhas(t *testing.T) {
	m := montar(t)
	p := m.pergunta(escolha("escolha", nil))
	r := "/api/perguntas/" + p.ID + "/responder"
	m.pede("POST", r, resposta(1, "sim", "", nil), 422, nil)
	m.pede("POST", r, resposta(1, "escolha", "", nil), 422, nil)
	m.pede("POST", r, resposta(1, "escolha", "", x{"escolhidas": []string{"Site", "Loja"}}), 422, nil)
	m.pede("POST", r, resposta(1, "escolha", "", x{"escolhidas": []string{"Não existe"}}), 422, nil)
	m.pede("POST", r, resposta(1, "escolha", "", x{"escolhidas": []string{"Tudo fora"}}), 428, nil)
	m.pede("POST", r, resposta(1, "escolha", "mas só depois do Natal", x{"escolhidas": []string{"Loja"}}), 200, nil)
	m.adiantar(time.Minute)
	e := m.rica(nil)
	if len(e.Respostas) != 1 || fmt.Sprint(e.Respostas[0].Escolhidas) != "[Loja]" || !e.Respostas[0].Autoriza || e.Respostas[0].SemVolta != "" || e.Respostas[0].Palavras != "mas só depois do Natal" {
		t.Fatalf("%+v", e)
	}
	// Mais de uma, na ordem da pergunta; e recusar todas.
	p = m.pergunta(escolha("varias", x{"titulo": "Quais dias?"}))
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "escolha", "", x{"escolhidas": []string{"Quinta", "Site"}}), 200, nil)
	p = m.pergunta(escolha("escolha", x{"titulo": "Algum desses?"}))
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "nao", "", nil), 200, nil)
	p = m.pergunta(x{"tipo": "aberta", "titulo": "Como você descreve a marca?", "se_sim": "", "se_nao": ""})
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "texto", "simples", nil), 200, nil)
	m.adiantar(time.Minute)
	e = m.rica(nil)
	if len(e.Respostas) != 3 {
		t.Fatalf("%+v", e)
	}
	for _, r := range e.Respostas {
		if r.Decisao == "escolha" && fmt.Sprint(r.Escolhidas) != "[Site Quinta]" || r.Autoriza != (r.Decisao == "escolha") {
			t.Fatalf("%+v", r)
		}
	}
	for nome, p := range map[string]x{
		"uma opção só": escolha("escolha", x{"opcoes": []string{"A"}}), "repetida": escolha("escolha", x{"opcoes": []string{"Azul", "azul "}}),
		"treze": escolha("varias", x{"opcoes": []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "13"}}), "tipo": escolha("talvez", nil), "campo da opção": escolha("escolha", x{"opcoes": []x{{"nome": "a", "explca": "b"}, {"nome": "c"}}}),
	} {
		m.agente(m.chave, "POST", "/perguntas", pergunta(p), 422, nil)
		_ = nome
	}
}

// A trava acompanha a opção: trocar as palavras da opção perigosa não a solta.
func TestOpcaoSemVolta(t *testing.T) {
	m := montar(t)
	p := m.pergunta(escolha("escolha", nil))
	m.agente(m.chave, "PUT", "/perguntas/"+p.ID, x{"opcoes": []string{"Site", "Terceira"}}, 200, nil)
	r := "/api/perguntas/" + p.ID + "/responder"
	m.pede("POST", r, resposta(2, "escolha", "", x{"escolhidas": []string{"Terceira"}}), 428, nil)
	m.pede("POST", r, resposta(2, "escolha", "", x{"escolhidas": []string{"Terceira"}, "confirmou": true}), 200, nil)
	m.adiantar(time.Minute)
	if e := m.rica(nil); e.Respostas[0].SemVolta != "apagar" {
		t.Fatalf("%+v", e)
	}
	if r := m.pergunta(escolha("escolha", x{"conversa": "outra", "opcoes": []string{"Site", "Terceira"}})); r.JaDecidido != nil {
		t.Fatal("reaproveitou uma escolha sem volta")
	}
}

func TestTextoRevisado(t *testing.T) {
	m := montar(t)
	p := m.pergunta(x{"texto": "Oi, tudo bem?"})
	m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, "sim", "", x{"textoFinal": "Oi! Tudo certo?\n"}), 200, nil)
	q := m.pergunta(x{"titulo": "Outro texto?", "texto": "Igual."})
	m.pede("POST", "/api/perguntas/"+q.ID+"/responder", resposta(1, "sim", "", x{"textoFinal": "Igual."}), 200, nil)
	m.adiantar(time.Minute)
	e := m.rica(nil)
	if len(e.Respostas) != 2 {
		t.Fatalf("%+v", e)
	}
	finais := map[string]bool{e.Respostas[0].TextoFinal: true, e.Respostas[1].TextoFinal: true}
	if !finais["Oi! Tudo certo?\n"] || !finais[""] {
		t.Fatalf("%+v", e)
	}
}

// "pega a resposta na hora que eu mandar [...] vai acumulando as respostas lá"
func TestAcumulaAteEleMandar(t *testing.T) {
	m := montar(t)
	m.pede("PUT", "/api/eu/acumular", x{"sim": true}, 204, nil)
	a, b := m.pergunta(nil), m.pergunta(x{"titulo": "Segunda?"})
	var r struct{ ID string }
	m.pede("POST", "/api/perguntas/"+a.ID+"/responder", resposta(1, "sim", "", nil), 200, &r)
	m.pede("POST", "/api/perguntas/"+b.ID+"/responder", resposta(1, "nao", "", nil), 200, nil)
	m.adiantar(time.Hour)
	if e := m.rica(x{"espera_s": 1}); len(e.Respostas) != 0 {
		t.Fatalf("saiu sem ele mandar: %+v", e)
	}
	// Enquanto acumula, dá para mudar à vontade: o agente só vê a última.
	m.pede("POST", "/api/perguntas/"+a.ID+"/responder", resposta(1, "texto", "mudei", x{"corrige": r.ID}), 200, nil)
	m.adiantar(time.Minute)
	var q struct {
		Prontas  int
		Acumular bool
	}
	m.pede("GET", "/api/painel", nil, 200, &q)
	if q.Prontas != 2 || !q.Acumular {
		t.Fatalf("%+v", q)
	}
	m.pede("POST", "/api/entregar", x{"perguntas": []string{a.ID}}, 200, nil)
	if e := m.rica(x{"espera_s": 5}); len(e.Respostas) != 1 || e.Respostas[0].Palavras != "mudei" {
		t.Fatalf("%+v", e)
	}
	// Ele pediu no chat: a busca direta leva o resto.
	if e := m.rica(nil); len(e.Respostas) != 1 || e.Respostas[0].Decisao != "nao" {
		t.Fatalf("%+v", e)
	}
	// Mudou de ideia sobre o que o agente já leu: a correção não fica esperando.
	var d struct {
		Pergunta struct{ Resposta struct{ ID string } }
	}
	m.pede("GET", "/api/perguntas/"+a.ID, nil, 200, &d)
	m.pede("POST", "/api/perguntas/"+a.ID+"/responder", resposta(1, "dispensa", "", x{"corrige": d.Pergunta.Resposta.ID}), 200, nil)
	m.adiantar(time.Minute)
	if e := m.rica(x{"espera_s": 5}); len(e.Respostas) != 1 || e.Respostas[0].Decisao != "dispensa" || e.Respostas[0].Autoriza {
		t.Fatalf("%+v", e)
	}
}

type historico struct {
	Itens  []struct{ ID string }
	Mais   bool
	Contas map[string]int
}

func TestHistoricoSeOrganiza(t *testing.T) {
	m := montar(t)
	var ids []string
	for i, tipo := range []string{"sim", "nao", "texto", "sim"} {
		p := m.pergunta(x{"titulo": fmt.Sprintf("Caso %d do histórico?", i)})
		m.pede("POST", "/api/perguntas/"+p.ID+"/responder", resposta(1, tipo, "recado", nil), 200, nil)
		ids = append(ids, p.ID)
		m.adiantar(time.Second)
	}
	ver := func(q string) (h historico) {
		t.Helper()
		m.pede("GET", "/api/decisoes?"+q, nil, 200, &h)
		return
	}
	if h := ver("tipo=sim"); len(h.Itens) != 2 || h.Contas["todas"] != 4 || h.Contas["nao"] != 1 || h.Itens[0].ID != ids[3] {
		t.Fatalf("%+v", h)
	}
	if h := ver("busca=caso+2"); len(h.Itens) != 1 {
		t.Fatalf("%+v", h)
	}
	aberta := m.pergunta(x{"titulo": "Ainda aberta?"})
	m.pede("POST", "/api/perguntas/"+aberta.ID+"/lixeira", x{"sim": true}, 422, nil)
	m.pede("POST", "/api/perguntas/"+ids[0]+"/lixeira", x{"sim": true}, 204, nil)
	m.adiantar(time.Minute)
	if e := m.rica(nil); len(e.Respostas) != 3 {
		t.Fatalf("o que está na lixeira não sai: %+v", e)
	}
	if h := ver(""); h.Contas["todas"] != 3 || h.Contas["lixeira"] != 1 {
		t.Fatalf("%+v", h)
	}
	if h := ver("lixeira=1"); len(h.Itens) != 1 || h.Itens[0].ID != ids[0] {
		t.Fatalf("%+v", h)
	}
	m.pede("POST", "/api/perguntas/"+ids[0]+"/lixeira", x{"sim": false}, 204, nil)
	if e := m.rica(nil); len(e.Respostas) != 1 {
		t.Fatalf("%+v", e)
	}
}

func TestFrenteRenomeadaContinuaSendoAMesma(t *testing.T) {
	m := montar(t)
	p := m.pergunta(nil)
	id := m.painel().Frentes[0].ID
	m.pede("PATCH", fmt.Sprintf("/api/frentes/%d", id), x{"nome": "Velas da Nina", "icone": "raio", "cor": 3}, 204, nil)
	m.pergunta(x{"titulo": "Com o nome velho?"})
	m.pergunta(x{"titulo": "Com o nome novo?", "frente": "velas da nina"})
	if f := m.painel().Frentes; len(f) != 1 || f[0].Nome != "Velas da Nina" || f[0].Icone != "raio" {
		t.Fatalf("%+v", f)
	}
	m.pergunta(x{"titulo": "Outra frente?", "frente": "Podcast"})
	m.pede("PATCH", fmt.Sprintf("/api/frentes/%d", id), x{"nome": "PODCAST", "icone": "raio", "cor": 3}, 422, nil)
	outra := m.painel().Frentes[0].ID
	if outra == id {
		outra = m.painel().Frentes[1].ID
	}
	m.pede("PATCH", "/api/perguntas/"+p.ID, x{"urgencia": 3, "frente": outra}, 204, nil)
	m.pede("PATCH", "/api/perguntas/"+p.ID, x{"frente": 999}, 404, nil)
}
