package servidor

import (
	"crypto/sha256"
	"sync"
	"time"
)

// freio segura quem erra a senha muitas vezes. Fica na memória: reiniciar o
// painel zera, o que é aceitável para um painel de poucas pessoas.
type freio struct {
	mu sync.Mutex
	m  map[[16]byte]*registro
	// varrido é a última limpeza. Varrer a cada pedido deixaria todos esperando.
	varrido time.Time
}

type registro struct {
	erros int
	ate   time.Time
	visto time.Time
}

// limite diz quantas vezes dá para tentar antes de esperar, e a maior espera.
type limite struct {
	chave  string
	livres int
	teto   time.Duration
}

func novoFreio() *freio { return &freio{m: map[[16]byte]*registro{}} }

func resumir(chave string) [16]byte {
	h := sha256.Sum256([]byte(chave))
	return [16]byte(h[:16])
}

// tentar reserva uma tentativa em todos os limites, de uma vez só. Contar antes
// de conferir a senha impede que uma rajada em paralelo passe inteira. Quem
// acerta chama acertou, e a conta volta a zero.
func (f *freio) tentar(limites ...limite) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	agora := time.Now()
	if len(f.m) > 5000 && agora.Sub(f.varrido) > time.Minute {
		f.varrido = agora
		for k, x := range f.m {
			if agora.Sub(x.visto) > time.Hour {
				delete(f.m, k)
			}
		}
	}
	regs := make([]*registro, len(limites))
	for i, l := range limites {
		x := f.m[resumir(l.chave)]
		if x == nil || agora.Sub(x.visto) > time.Hour {
			x = &registro{}
		}
		if agora.Before(x.ate) {
			return false
		}
		regs[i] = x
	}
	for i, l := range limites {
		x := regs[i]
		x.erros++
		x.visto = agora
		if x.erros >= l.livres {
			x.ate = agora.Add(min(l.teto, 5*time.Second<<min(x.erros-l.livres, 10)))
		}
		f.m[resumir(l.chave)] = x
	}
	return true
}

func (f *freio) acertou(limites ...limite) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, l := range limites {
		delete(f.m, resumir(l.chave))
	}
}
