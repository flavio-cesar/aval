package servidor

import (
	"sync"
	"time"
)

// ritmo limita quantos pedidos cada agente faz, para um laço descontrolado não
// afogar o painel.
type ritmo struct {
	mu sync.Mutex
	m  map[int64]*balde
}

type balde struct {
	saldo float64
	visto time.Time
}

const (
	porSegundo = 10.0
	folga      = 120.0
)

func novoRitmo() *ritmo { return &ritmo{m: map[int64]*balde{}} }

func (r *ritmo) pode(agente int64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	agora := time.Now()
	b := r.m[agente]
	if b == nil {
		b = &balde{saldo: folga, visto: agora}
		r.m[agente] = b
	}
	b.saldo = min(folga, b.saldo+agora.Sub(b.visto).Seconds()*porSegundo)
	b.visto = agora
	if b.saldo < 1 {
		return false
	}
	b.saldo--
	return true
}
