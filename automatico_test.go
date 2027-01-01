package main

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func portaLivre(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	_, p, _ := net.SplitHostPort(l.Addr().String())
	return p
}

func TestPararDesligaDeVerdade(t *testing.T) {
	navegador = "nao"
	dados, porta := t.TempDir(), portaLivre(t)
	// Um pedido velho não pode derrubar o painel que acabou de ligar.
	if err := os.WriteFile(filepath.Join(dados, pedidoDeParada), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	fim := make(chan error, 1)
	go func() { fim <- rodar([]string{"-sem-navegador", "-dados", dados, "-porta", porta}) }()
	for i := 0; !ligado(porta); i++ {
		if i > 100 {
			t.Fatal("não ligou")
		}
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(700 * time.Millisecond)
	if painel, deExemplo := quemAtende(t.Context(), porta); !painel || deExemplo {
		t.Fatal("o pedido velho derrubou o painel, ou ele não se reconhece")
	}
	if err := rodar([]string{"-dados", dados, "-porta", porta}); err != nil {
		t.Fatalf("ligar de novo devia só abrir a tela: %v", err)
	}
	if err := rodar([]string{"parar", "-dados", dados, "-porta", porta}); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-fim:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a porta fechou, mas o programa não terminou")
	}
	if err := rodar([]string{"parar", "-dados", dados, "-porta", porta}); err != nil {
		t.Fatalf("parar o que já parou não é erro: %v", err)
	}
}

func TestPararFechaOExemplo(t *testing.T) {
	navegador = "nao"
	t.Setenv("PAINEL_PASTA", t.TempDir())
	porta := portaLivre(t)
	fim := make(chan error, 1)
	go func() { fim <- rodar([]string{"exemplo", "-porta", porta}) }()
	for i := 0; !ligado(porta); i++ {
		if i > 100 {
			t.Fatal("não ligou")
		}
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(700 * time.Millisecond)
	if err := rodar([]string{"-porta", porta}); err == nil || !strings.Contains(err.Error(), "exemplo") {
		t.Fatalf("devia avisar que é o exemplo que está ali: %v", err)
	}
	if err := rodar([]string{"parar", "-porta", porta}); err != nil {
		t.Fatal(err)
	}
	if err := <-fim; err != nil {
		t.Fatal(err)
	}
}

func TestPararNaoMexeEmOutroPrograma(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	_, porta, _ := net.SplitHostPort(l.Addr().String())
	ctx, fim := context.WithTimeout(t.Context(), time.Second)
	defer fim()
	dados := t.TempDir()
	if err := pararPainel(ctx, dados, porta); err == nil {
		t.Fatal("disse que desligou o que não é dele")
	}
	if painel, _ := quemAtende(t.Context(), porta); painel {
		t.Fatal("confundiu outro programa com um painel")
	}
}

func TestAutomaticoRecusaAntesDeMexerNoComputador(t *testing.T) {
	if runtime.GOOS != "windows" {
		if err := automatico(opcoes{}, nil); err == nil || !strings.Contains(err.Error(), "só existe no Windows") {
			t.Errorf("fora do Windows devia avisar: %v", err)
		}
		return
	}
	for _, c := range []struct {
		o      opcoes
		soltos []string
		diz    string
	}{
		{opcoes{dados: t.TempDir(), porta: "4785"}, nil, "crie seu acesso"},
		{opcoes{dados: t.TempDir(), dominio: "painel.exemplo.com"}, nil, "servidor"},
		{opcoes{}, []string{"ligar"}, "escreva assim"},
	} {
		if err := automatico(c.o, c.soltos); err == nil || !strings.Contains(err.Error(), c.diz) {
			t.Errorf("esperava %q, veio %v", c.diz, err)
		}
	}
}

func TestInicioGuardaSoOQueFogeDoPadrao(t *testing.T) {
	casa, _ := os.UserHomeDir()
	padrao := filepath.Join(casa, ".painel-decisoes", "dados")
	if a := argumentosDoInicio(opcoes{dados: padrao, porta: "4785"}); len(a) != 0 {
		t.Errorf("no padrão não precisa de nada: %q", a)
	}
	outra := filepath.Join(t.TempDir(), "com espaço")
	a := strings.Join(argumentosDoInicio(opcoes{dados: outra, porta: "4795"}), "|")
	if a != "-dados|"+outra+"|-porta|4795" {
		t.Errorf("%q", a)
	}
}
