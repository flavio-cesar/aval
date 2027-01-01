package banco

import (
	"sync"
	"testing"
)

// O painel ligando e um comando de agente podem abrir o banco no mesmo instante.
func TestAbrirJuntos(t *testing.T) {
	pasta := t.TempDir()
	if _, err := AbrirCofre(pasta); err != nil {
		t.Fatal(err)
	}
	var g sync.WaitGroup
	for range 6 {
		g.Go(func() {
			b, err := Abrir(t.Context(), pasta)
			if err != nil {
				t.Error(err)
				return
			}
			b.Fechar()
		})
	}
	g.Wait()
}
