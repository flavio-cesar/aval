package servidor

import (
	"fmt"
	"net/http"
	"sync"
	"time"
)

// ponte avisa quem está esperando de que algo mudou: as telas abertas e os
// agentes que aguardam resposta. O aviso não leva dado nenhum; cada um busca o
// que pode ver.
type ponte struct {
	mu       sync.Mutex
	ouvintes map[chan struct{}]int64 // quem espera: 0 é a tela do dono
}

func novaPonte() *ponte { return &ponte{ouvintes: map[chan struct{}]int64{}} }

func (p *ponte) publicar() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for c := range p.ouvintes {
		select {
		case c <- struct{}{}:
		default: // já tem um aviso esperando
		}
	}
}

const maxOuvintes = 20

// entrar tem um limite por agente: um deles esperando demais não tira o lugar
// dos outros nem da tela do dono.
func (p *ponte) entrar(quem int64) (chan struct{}, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	for _, q := range p.ouvintes {
		if q == quem {
			n++
		}
	}
	if n >= maxOuvintes {
		return nil, false
	}
	c := make(chan struct{}, 1)
	p.ouvintes[c] = quem
	return c, true
}

func (p *ponte) sair(c chan struct{}) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.ouvintes, c)
}

// aoVivo mantém a tela atualizada por Server-Sent Events. A sessão é conferida
// de novo a cada aviso, então sair em outro aparelho fecha esta tela.
func (s *Servidor) aoVivo(w http.ResponseWriter, r *http.Request) {
	token, selo := s.lerCookie(r), r.Header.Get(cabecalhoSelo)
	if _, err := s.contas.Quem(r.Context(), token, selo); err != nil {
		s.erro(w, r, err)
		return
	}
	c, ok := s.ponte.entrar(0)
	if !ok {
		s.erro(w, r, errMuitas)
		return
	}
	defer s.ponte.sair(c)
	controle := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	escrever := func(tipo string) bool {
		controle.SetWriteDeadline(time.Now().Add(20 * time.Second)) //nolint:errcheck // o Write acusa
		if _, err := fmt.Fprintf(w, "event: %s\ndata: {}\n\n", tipo); err != nil {
			return false
		}
		return controle.Flush() == nil
	}
	if !escrever("ola") {
		return
	}
	pulso := time.NewTicker(25 * time.Second)
	defer pulso.Stop()
	for {
		tipo := "mudou"
		select {
		case <-r.Context().Done():
			return
		case <-pulso.C:
			tipo = "pulso"
		case <-c:
		}
		if _, err := s.contas.Quem(r.Context(), token, selo); err != nil {
			escrever("fim")
			return
		}
		if !escrever(tipo) {
			return
		}
	}
}
