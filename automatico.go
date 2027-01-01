package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/flavio-cesar/aval/interno/agente"
	"github.com/flavio-cesar/aval/marca"
)

// pedidoDeParada é um arquivo na pasta de dados. Quem pode escrever ali já manda
// no painel, então não precisa de senha, e serve igual em qualquer sistema.
const pedidoDeParada = "parar"

// automatico faz o painel ligar junto com o computador, sem janela.
func automatico(o opcoes, soltos []string) error {
	if len(soltos) > 1 || len(soltos) == 1 && soltos[0] != "desligar" {
		return errors.New("escreva assim: painel automatico, ou painel automatico desligar")
	}
	if runtime.GOOS != "windows" {
		return errors.New("por enquanto, ligar junto com o computador só existe no Windows. No Linux e no macOS, use o systemd ou o launchd com: painel -sem-navegador")
	}
	if len(soltos) == 1 {
		if err := tirarDoInicio(); err != nil {
			return err
		}
		fmt.Printf("\n  Pronto. O %s não liga mais sozinho. Se ele está ligado agora, continua: para fechar, painel parar.\n\n", marca.Atual.Nome)
		return nil
	}
	if o.dominio != "" || o.proxy {
		return errors.New("num servidor, quem liga o painel sozinho é o systemd ou parecido. Este comando é para o seu computador")
	}
	if _, err := os.Stat(filepath.Join(o.dados, "decisoes.db")); err != nil {
		return errors.New("ligue o painel uma vez e crie seu acesso antes")
	}
	eu, err := os.Executable()
	if err != nil {
		return err
	}
	if r, err := filepath.Rel(os.TempDir(), eu); err == nil && filepath.IsLocal(r) {
		return errors.New("o programa está numa pasta temporária, que o computador limpa. Mova para uma pasta fixa e tente de novo")
	}
	if err := porNoInicio(append([]string{eu, "fundo"}, argumentosDoInicio(o)...)); err != nil {
		return err
	}
	fmt.Printf("\n  Pronto. O %s liga sozinho quando você entrar no computador, sem janela.\n", marca.Atual.Nome)
	fmt.Printf("  A tela fica em http://localhost:%s, e o registro em %s\n", o.porta, registro(o.dados))
	fmt.Printf("  Para fechar: painel parar. Para voltar atrás: painel automatico desligar.\n\n")
	return nil
}

// argumentosDoInicio repete só o que foge do padrão: as variáveis de ambiente
// desta janela não existem quando o computador liga.
func argumentosDoInicio(o opcoes) []string {
	var a []string
	if dados, err := filepath.Abs(o.dados); err == nil && dados != filepath.Join(agente.PastaPadrao(), "dados") {
		a = append(a, "-dados", dados)
	}
	if o.porta != "4785" {
		a = append(a, "-porta", o.porta)
	}
	if o.celular != "" {
		a = append(a, "-celular", o.celular)
	}
	return a
}

func registro(dados string) string { return filepath.Join(dados, "painel.log") }

// abrirRegistro continua o registro, e recomeça quando ele passa de 2 MB.
func abrirRegistro(dados string) (*os.File, error) {
	if err := os.MkdirAll(dados, 0o700); err != nil {
		return nil, err
	}
	n := registro(dados)
	if i, err := os.Stat(n); err == nil && i.Size() > 2<<20 {
		if err := os.Rename(n, filepath.Join(dados, "painel-anterior.log")); err != nil {
			return nil, err
		}
	}
	return os.OpenFile(n, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
}

// vigiarParada devolve um contexto que termina quando alguém roda painel parar.
func vigiarParada(ctx context.Context, dados string) (context.Context, context.CancelFunc) {
	ctx, parar := context.WithCancel(ctx)
	arquivo := filepath.Join(dados, pedidoDeParada)
	os.Remove(arquivo) //nolint:errcheck // pedido velho não vale; quase nunca existe
	go func() {
		t := time.NewTicker(500 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if _, err := os.Stat(arquivo); err == nil {
					os.Remove(arquivo) //nolint:errcheck // o próximo início limpa
					parar()
					return
				}
			}
		}
	}()
	return ctx, parar
}

// pararPainel fecha o painel que está ligado nesta pasta, com ou sem janela.
func pararPainel(ctx context.Context, dados, porta string) error {
	if !ligado(porta) {
		fmt.Printf("\n  O %s já está desligado.\n\n", marca.Atual.Nome)
		return nil
	}
	if _, deExemplo := quemAtende(ctx, porta); deExemplo {
		dados = filepath.Join(agente.Pasta(), "exemplo")
	}
	arquivo := filepath.Join(dados, pedidoDeParada)
	if err := os.WriteFile(arquivo, nil, 0o600); err != nil {
		return fmt.Errorf("não achei o painel na pasta %s", dados)
	}
	for range 50 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
		if !ligado(porta) {
			fmt.Printf("\n  Pronto. O %s está desligado.\n\n", marca.Atual.Nome)
			return nil
		}
	}
	os.Remove(arquivo) //nolint:errcheck // ninguém leu
	return fmt.Errorf("ele não respondeu. O que está na porta %s pode ser outro programa, ou o painel de outra pasta", porta)
}

func ligado(porta string) bool {
	c, err := net.DialTimeout("tcp", "127.0.0.1:"+porta, time.Second)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// quemAtende diz se quem está na porta é um painel, e se é o de exemplo.
func quemAtende(ctx context.Context, porta string) (painel, deExemplo bool) {
	ctx, fim := context.WithTimeout(ctx, 2*time.Second)
	defer fim()
	p, err := http.NewRequestWithContext(ctx, "GET", "http://127.0.0.1:"+porta+"/api/estado", nil)
	if err != nil {
		return false, false
	}
	r, err := http.DefaultClient.Do(p)
	if err != nil {
		return false, false
	}
	defer r.Body.Close()
	var e struct {
		Marca   string
		Exemplo *struct{}
	}
	if json.NewDecoder(http.MaxBytesReader(nil, r.Body, 64<<10)).Decode(&e) != nil || e.Marca != marca.Atual.Nome {
		return false, false
	}
	return true, e.Exemplo != nil
}
