package servidor

import (
	"crypto/rand"
	"strings"
	"sync"
	"time"

	"github.com/flavio-cesar/aval/interno/contas"
)

// ligacoes guarda, por poucos minutos e só na memória, os códigos que ligam um
// agente. O código vai no terminal no lugar da chave, então a chave não fica no
// histórico de comandos.
type ligacoes struct {
	mu sync.Mutex
	m  map[string]ligacao
}

type ligacao struct {
	nome, chave string
	ate         time.Time
}

const validadeCodigo = 10 * time.Minute

func (l *ligacoes) nova(nome, chave string) string {
	const letras = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
	b := make([]byte, 10)
	rand.Read(b)
	for i := range b {
		b[i] = letras[int(b[i])%len(letras)]
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.m == nil {
		l.m = map[string]ligacao{}
	}
	for c, x := range l.m {
		if time.Now().After(x.ate) {
			delete(l.m, c)
		}
	}
	l.m[string(b)] = ligacao{nome, chave, time.Now().Add(validadeCodigo)}
	return string(b[:5]) + "-" + string(b[5:])
}

func (l *ligacoes) usar(codigo string) (ligacao, bool) {
	codigo = strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(codigo))
	l.mu.Lock()
	defer l.mu.Unlock()
	x, ok := l.m[codigo]
	delete(l.m, codigo)
	return x, ok && time.Now().Before(x.ate)
}

func (s *Servidor) ligarAgente(p *pedido) (any, error) {
	v, err := ler[struct{ Codigo string }](p)
	if err != nil {
		return nil, err
	}
	if !s.freio.tentar(limite{"ligar:" + s.rede(p.Request), 8, 15 * time.Minute}) {
		return nil, errMuitas
	}
	x, ok := s.ligacoes.usar(v.Codigo)
	if !ok {
		return nil, contas.Recusa("codigo", "Esse código não vale mais. No painel, abra Conexões MCP e gere outro.")
	}
	s.freio.acertou(limite{"ligar:" + s.rede(p.Request), 8, 15 * time.Minute})
	return map[string]string{"nome": x.nome, "chave": x.chave}, nil
}
