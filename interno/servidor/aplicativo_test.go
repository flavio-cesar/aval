package servidor

import (
	"bufio"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Roda o código de rede do aplicativo de verdade, em Java, contra este painel. Só
// o Android em volta é de mentira. Precisa do JDK; sem ele, o teste é pulado.
func TestAplicativo(t *testing.T) {
	if testing.Short() {
		t.Skip("demora alguns segundos")
	}
	for _, x := range []string{"javac", "bash"} {
		if _, err := exec.LookPath(x); err != nil {
			t.Skip("falta " + x)
		}
	}
	classes := filepath.ToSlash(t.TempDir())
	if s, err := exec.Command("bash", "../../celular/teste/montar.sh", classes).CombinedOutput(); err != nil {
		t.Skipf("não compilou neste computador: %v\n%s", err, s)
	}
	m := montar(t)
	c := ligarCentral(t, m)
	v, err := c.Convidar(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	java := exec.Command("java", "-cp", classes, "io.github.flaviocesar.painel.Simula")
	entrada, _ := java.StdinPipe()
	saida, _ := java.StdoutPipe()
	if err := java.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { entrada.Close(); java.Wait() }()
	r := bufio.NewReader(saida)
	pede := func(ordem, espera string) {
		t.Helper()
		io.WriteString(entrada, ordem+"\n")
		l, err := r.ReadString('\n')
		if err != nil || !strings.Contains(l, espera) {
			t.Fatalf("%.20s: %q %v", ordem, l, err)
		}
	}
	pede("parear "+v.Texto, "ligado")
	// Em 23/12/2026, o serviço de avisos nascia junto com a tela e a derrubava: o
	// celular tinha ligado, mas a pessoa via erro e tentava outra vez.
	for range 5 {
		pede("abrir", "HTTP/1.1")
	}
	pede("trocar-rede", "ok") // esta sim é uma troca: tudo abre de novo
	pede("GET /saude", "200")
	pede("esquecer", "ok")
	pede("parear "+v.Texto, "ligado") // e aí o código estava gasto
	pede("GET /saude", "200")
	pede("caminho-velho", "ok") // o roteador trocou o número do computador
	pede("GET /saude", "200")
	xs, _ := c.Aparelhos(t.Context())
	if len(xs) != 1 {
		t.Fatalf("ficaram %d celulares", len(xs))
	}
	pede("avisos", "ok")
	time.Sleep(500 * time.Millisecond)
	if err := c.Desligar(t.Context(), xs[0].ID); err != nil {
		t.Fatal(err)
	}
	pede("GET /saude", "ERRO")
	pede("parear "+v.Texto, "errado")
}
