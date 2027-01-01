// O painel inteiro: servidor, tela, banco e comandos dos agentes num arquivo só.
package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"golang.org/x/crypto/acme/autocert"

	"github.com/flavio-cesar/aval/interno/agente"
	"github.com/flavio-cesar/aval/interno/banco"
	"github.com/flavio-cesar/aval/interno/contas"
	"github.com/flavio-cesar/aval/interno/exemplo"
	"github.com/flavio-cesar/aval/interno/servidor"
	"github.com/flavio-cesar/aval/marca"
)

//go:embed all:web/dist
var tela embed.FS

var versao = "0.1.0"

const ajuda = `%s, versão %s

Para você:
  painel                    liga o painel neste computador
  painel exemplo            liga com perguntas inventadas, para experimentar
  painel automatico         liga sozinho com o computador, sem janela (só no Windows).
                            painel automatico desligar volta atrás
  painel parar              desliga o painel, com ou sem janela
  painel senha              troca a senha
  painel celular            liga um celular: mostra o QR Code e o código para colar
  painel celular -apk PASTA  também copia o aplicativo de Android para essa pasta

  painel ponte ENDEREÇO     usa uma ponte sua para o celular funcionar fora de casa
                            (desligar no lugar do endereço volta atrás)

Para os agentes:
  painel agente NOME        liga um agente neste computador, com um comando só
  painel conectar CÓDIGO    liga um agente de outro computador, com o código que o painel mostra
  painel mcp                ferramentas MCP, para Claude Code, Codex e outros
  painel perguntar [ARQ]    cria perguntas de um JSON (arquivo ou entrada padrão)
  painel esperar [ID ...]   espera a resposta e mostra
  painel respostas          mostra o que já foi respondido, sem esperar
  painel atualizar ID [ARQ] muda uma pergunta
  painel retirar ID MOTIVO  tira uma pergunta que não importa mais
  painel assumir FRENTE     traz as perguntas de uma conversa que terminou
  painel andamento FRENTE rodando|pronto|parado "o que está acontecendo"

PAINEL_PASTA troca a pasta de tudo (dados e ligações dos agentes). O padrão é
.painel-decisoes, na sua pasta de usuário.

Opções:
  -dados PASTA      onde fica só o banco (PAINEL_DADOS)
  -porta N          porta local (PAINEL_PORTA, padrão: 4785). O aplicativo do celular
                    usa a seguinte
  -celular NOME     aceita também este endereço https, servido por uma rede privada
                    como o Tailscale nesta máquina (PAINEL_CELULAR)
  -dominio NOME     liga o HTTPS sozinho nesse domínio (PAINEL_DOMINIO)
  -atras-de-proxy   o https fica com o Caddy ou o Nginx desta máquina; diga também
                    -dominio, para atender só por ele (PAINEL_PROXY=1)
  -agente NOME      qual ligação usar, se houver mais de uma (PAINEL_AGENTE)
  -em claude|codex  com agente ou conectar: já registra o MCP no programa
  -prazo 8h         quanto o comando esperar aguarda
  -todas            esperar só termina com todas respondidas

Guias: https://github.com/flavio-cesar/aval/tree/main/docs
`

func main() {
	err := rodar(os.Args[1:])
	var s saidaCom
	switch {
	case err == nil || errors.Is(err, flag.ErrHelp):
		return
	case errors.As(err, &s):
		fmt.Fprintln(os.Stderr, s.texto)
		os.Exit(s.codigo)
	}
	fmt.Fprintln(os.Stderr, "\n  "+err.Error()+"\n")
	if runtime.GOOS == "windows" && len(os.Args) == 1 {
		fmt.Print("  Aperte Enter para fechar.")
		fmt.Scanln() //nolint:errcheck // só segura a janela
	}
	os.Exit(1)
}

// saidaCom termina com um código próprio, para scripts.
type saidaCom struct {
	codigo int
	texto  string
}

func (s saidaCom) Error() string { return s.texto }

func ambiente(nome, padrao string) string {
	if v := os.Getenv(nome); v != "" {
		return v
	}
	return padrao
}

func rodar(args []string) error {
	comando := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		comando, args = args[0], args[1:]
	}
	pasta := filepath.Join(agente.Pasta(), "dados")
	pasta = ambiente("PAINEL_DADOS", pasta)
	f := flag.NewFlagSet("painel", flag.ContinueOnError)
	f.Usage = func() { fmt.Printf(ajuda, marca.Atual.Nome, versao) }
	dados := f.String("dados", pasta, "")
	porta := f.String("porta", ambiente("PAINEL_PORTA", "4785"), "")
	dominio := f.String("dominio", ambiente("PAINEL_DOMINIO", ""), "")
	proxy := f.Bool("atras-de-proxy", ambiente("PAINEL_PROXY", "") == "1", "")
	celular := f.String("celular", ambiente("PAINEL_CELULAR", ""), "")
	semNavegador := f.Bool("sem-navegador", false, "")
	nome := f.String("agente", "", "")
	endereco := f.String("endereco", "", "")
	em := f.String("em", "", "")
	apk := f.String("apk", "", "")
	prazo := f.Duration("prazo", 8*time.Hour, "")
	todas := f.Bool("todas", false, "")
	// Aceita opções antes e depois do que não é opção.
	var soltos []string
	for len(args) > 0 {
		if err := f.Parse(args); err != nil {
			return err
		}
		args = f.Args()
		if len(args) > 0 {
			soltos, args = append(soltos, args[0]), args[1:]
		}
	}
	if comando == "exemplo" {
		// O exemplo apaga o que houver na pasta e usa senha pública: a pasta é
		// sempre a dele.
		*dados = filepath.Join(agente.Pasta(), "exemplo")
	}
	if *proxy && *dominio == "" {
		return errors.New("com -atras-de-proxy, diga também o endereço: -dominio painel.seusite.com. Sem ele, o painel atenderia por qualquer nome")
	}
	ctx, parar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer parar()

	o := opcoes{dados: *dados, porta: *porta, dominio: *dominio, celular: *celular, proxy: *proxy, navegador: !*semNavegador, exemplo: comando == "exemplo"}
	switch comando {
	case "", "exemplo":
		return ligar(ctx, o)
	case "automatico":
		return automatico(o, soltos)
	case "fundo": // é o que o Windows chama ao entrar
		return semJanela(o)
	case "parar":
		return pararPainel(ctx, *dados, *porta)
	case "celular":
		return ligarCelular(ctx, *dados, *porta, *apk)
	case "ponte":
		return usarPonte(ctx, *dados, soltos)
	case "senha":
		return trocarSenha(ctx, *dados)
	case "versao":
		fmt.Println(versao)
		return nil
	case "ajuda":
		f.Usage()
		return nil
	case "conectar":
		if len(soltos) != 1 {
			return errors.New("escreva assim: painel conectar CÓDIGO. O código aparece no painel, em Conexões MCP")
		}
		return conectar(ctx, soltos[0], *endereco, *porta, *em)
	case "agente":
		if len(soltos) != 1 {
			return errors.New(`escreva assim: painel agente "Claude Code"`)
		}
		return agenteLocal(ctx, *dados, soltos[0], *porta, *em)
	case "mcp", "perguntar", "esperar", "respostas", "atualizar", "retirar", "andamento", "assumir":
		return comoAgente(ctx, comando, soltos, *nome, *prazo, *todas)
	}
	f.Usage()
	return fmt.Errorf("não conheço o comando %q", comando)
}

func trocarSenha(ctx context.Context, dados string) error {
	if _, err := os.Stat(filepath.Join(dados, "decisoes.db")); err != nil {
		return fmt.Errorf("não achei um painel na pasta %s", dados)
	}
	b, err := banco.Abrir(ctx, dados)
	if err != nil {
		return err
	}
	defer b.Fechar() //nolint:errcheck // encerrando
	fmt.Print("Senha nova (aparece na tela): ")
	nova := lerLinha()
	if err := contas.Novo(b).RedefinirSenha(ctx, nova); err != nil {
		if errors.Is(err, contas.ErrNaoAchei) {
			return errors.New("este painel ainda não tem dono")
		}
		return err
	}
	fmt.Println("Pronto. Quem estava conectado precisa entrar de novo.")
	return nil
}

type opcoes struct {
	dados, porta, dominio, celular string
	proxy, navegador, exemplo      bool
}

func ligar(ctx context.Context, o opcoes) error {
	nomeNoProxy := ""
	if o.proxy && o.dominio != "" { // quem cuida do https é o proxy
		nomeNoProxy, o.dominio = o.dominio, ""
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	// A porta vem antes do banco: dois painéis na mesma pasta não podem coexistir.
	var l net.Listener
	if o.dominio == "" {
		var err error
		if l, err = net.Listen("tcp", "127.0.0.1:"+o.porta); err != nil {
			painel, deExemplo := quemAtende(ctx, o.porta)
			if deExemplo && !o.exemplo {
				return fmt.Errorf("o exemplo está ligado na porta %s. Feche com Ctrl+C na janela dele, ou com painel parar, e tente de novo", o.porta)
			}
			if painel && o.navegador && !o.exemplo {
				fmt.Printf("\n  O %s já está ligado em http://localhost:%s\n\n", marca.Atual.Nome, o.porta)
				abrirNavegador("http://localhost:" + o.porta)
				return nil
			}
			return fmt.Errorf("a porta %s já está em uso. Talvez o painel já esteja ligado: abra http://localhost:%s. Se for outro programa, escolha outra, pulando um número para o celular: -porta 4795", o.porta, o.porta)
		}
		defer l.Close()
	}
	if o.exemplo { // cada experiência começa limpa
		if err := exemplo.Limpar(o.dados); err != nil {
			return err
		}
	}
	b, err := banco.Abrir(ctx, o.dados)
	if err != nil {
		return err
	}
	defer b.Fechar() //nolint:errcheck // encerrando
	ctx, parar := vigiarParada(ctx, o.dados)
	defer parar()
	arquivos, err := fs.Sub(tela, "web/dist")
	if err != nil {
		return err
	}
	if p := os.Getenv("PAINEL_TELA"); p != "" { // para mexer no visual sem recompilar
		arquivos = os.DirFS(p)
	}
	op := servidor.Opcoes{Banco: b, Tela: arquivos, Log: log, AtrasDeProxy: o.proxy || o.celular != "", Versao: versao}
	if o.dominio == "" && !o.proxy && !o.exemplo {
		op.PortaCelular = portaCelular(o.porta)
	}
	switch {
	case o.dominio != "":
		op.Hosts = []string{o.dominio}
	case nomeNoProxy != "":
		op.Hosts = []string{nomeNoProxy}
	case !o.proxy:
		op.Hosts = []string{"localhost", "127.0.0.1", "::1"}
		if o.celular != "" {
			nome := strings.TrimSuffix(strings.TrimPrefix(o.celular, "https://"), "/")
			op.Hosts = append(op.Hosts, nome)
		}
	}
	if o.exemplo {
		op.Exemplo = &servidor.Acesso{Email: exemplo.Email, Senha: exemplo.Senha}
	}
	s, err := servidor.Novo(op)
	if err != nil {
		return err
	}
	if o.exemplo {
		if err := exemplo.Semear(ctx, b, s.Contas()); err != nil {
			return fmt.Errorf("montar o exemplo: %w", err)
		}
	}

	h := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 60 * time.Second, WriteTimeout: 90 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 32 << 10,
		ConnContext: servidor.Contexto,
		ErrorLog:    slog.NewLogLogger(log.Handler(), slog.LevelDebug)}
	publico := "http://localhost:" + o.porta
	erros := make(chan error, 3)
	var desafio *http.Server
	if o.dominio != "" {
		m := &autocert.Manager{Prompt: autocert.AcceptTOS, HostPolicy: autocert.HostWhitelist(o.dominio), Cache: autocert.DirCache(filepath.Join(o.dados, "certificados"))}
		desafio = &http.Server{Addr: ":80", Handler: m.HTTPHandler(nil), ReadHeaderTimeout: 10 * time.Second}
		h.Addr, h.TLSConfig = ":443", m.TLSConfig()
		publico = "https://" + o.dominio
		go func() { erros <- desafio.ListenAndServe() }()
		go func() { erros <- h.ListenAndServeTLS("", "") }()
	} else {
		go func() { erros <- h.Serve(l) }()
		if c := s.Celular(); c != nil {
			c.Escuta = os.Getenv("PAINEL_CELULAR_ENDERECO") // só os testes prendem num endereço
			go func() {
				if err := h.Serve(c); !errors.Is(err, net.ErrClosed) {
					erros <- err
				}
			}()
		}
	}

	entrada := publico
	fmt.Printf("\n  %s está ligado em %s\n", marca.Atual.Nome, publico)
	if o.celular != "" {
		fmt.Printf("  No celular: https://%s\n", op.Hosts[len(op.Hosts)-1])
	}
	if c := s.Codigo(); c != "" && !o.exemplo {
		entrada = publico + "/comecar#" + c
		fmt.Printf("\n  Primeiro acesso: %s\n  Código: %s\n", entrada, c)
	}
	fmt.Printf("\n  Para desligar, aperte Ctrl+C.\n\n")
	if o.navegador && o.dominio == "" && !o.proxy {
		abrirNavegador(entrada)
	}

	trabalho, pararTrabalho := context.WithCancel(ctx)
	fim := make(chan struct{})
	go func() { defer close(fim); s.Trabalhar(trabalho) }()
	defer func() { pararTrabalho(); <-fim }()

	select {
	case err = <-erros:
	case <-ctx.Done():
		err = nil
	}
	saindo, cancelar := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancelar()
	if h.Shutdown(saindo) != nil { // telas ao vivo seguram a conexão
		h.Close() //nolint:errcheck // encerrando
	}
	if desafio != nil {
		desafio.Close() //nolint:errcheck // idem
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// No programa de teste (-ldflags "-X main.navegador=nao") nada abre na tela de ninguém.
var navegador = "sim"

func abrirNavegador(url string) {
	if navegador != "sim" {
		return
	}
	switch runtime.GOOS {
	case "windows":
		exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start() //nolint:errcheck // é só conforto
	case "darwin":
		exec.Command("open", url).Start() //nolint:errcheck // idem
	}
}
