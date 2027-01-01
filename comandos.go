package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	aplicativo "github.com/flavio-cesar/aval/celular"
	"github.com/flavio-cesar/aval/interno/agente"
	"github.com/flavio-cesar/aval/interno/banco"
	"github.com/flavio-cesar/aval/interno/celular"
	"github.com/flavio-cesar/aval/interno/contas"
	"github.com/flavio-cesar/aval/marca"
)

func portaCelular(porta string) string {
	n, err := strconv.Atoi(porta)
	if err != nil {
		return ""
	}
	return strconv.Itoa(n + 1)
}

// ligarCelular faz pelo terminal o mesmo que o botão do painel. Um agente pode
// rodar e mandar a imagem na conversa.
func ligarCelular(ctx context.Context, dados, porta, apk string) error {
	if apk != "" {
		corpo := aplicativo.APK()
		if len(corpo) == 0 {
			return errors.New("esta versão saiu sem o aplicativo de Android")
		}
		arquivo := filepath.Join(apk, marca.Atual.Nome+".apk")
		if err := os.WriteFile(arquivo, corpo, 0o644); err != nil {
			return err
		}
		fmt.Printf("\n  Aplicativo: %s\n", arquivo)
	}
	if _, err := os.Stat(filepath.Join(dados, "decisoes.db")); err != nil {
		return errors.New("ligue o painel uma vez e crie seu acesso antes de ligar um celular")
	}
	n, err := net.DialTimeout("tcp", "127.0.0.1:"+porta, 2*time.Second)
	if err != nil {
		return errors.New("o painel está desligado. Ligue com: painel")
	}
	n.Close()
	b, err := banco.Abrir(ctx, dados)
	if err != nil {
		return err
	}
	defer b.Fechar() //nolint:errcheck // encerrando
	c, err := celular.Convidar(ctx, b, portaCelular(porta))
	if err != nil {
		return err
	}
	desenho, err := c.NoTerminal()
	if err != nil {
		return err
	}
	imagem, err := c.PNG()
	if err != nil {
		return err
	}
	arquivo := filepath.Join(agente.Pasta(), "ligar-celular.png")
	if err := os.WriteFile(arquivo, imagem, 0o600); err != nil {
		return err
	}
	fmt.Printf("\n%s\n  No aplicativo, leia o QR Code ou cole este código:\n\n  %s\n\n  Para digitar: endereço %s, código %s\n  Imagem: %s\n\n  Vale por 10 minutos e liga um celular só.\n\n", desenho, c.Texto, c.Endereco, c.Codigo, arquivo)
	return nil
}

// usarPonte guarda o endereço da ponte e mostra a chave que ela precisa conhecer.
func usarPonte(ctx context.Context, dados string, soltos []string) error {
	if _, err := os.Stat(filepath.Join(dados, "decisoes.db")); err != nil {
		return fmt.Errorf("não achei um painel na pasta %s", dados)
	}
	if len(soltos) > 0 {
		endereco := soltos[0]
		if endereco == "desligar" {
			endereco = ""
		}
		if err := celular.UsarPonte(dados, endereco); err != nil {
			return err
		}
	}
	b, err := banco.Abrir(ctx, dados)
	if err != nil {
		return err
	}
	defer b.Fechar() //nolint:errcheck // encerrando
	chave, err := celular.ChaveDaPonte(ctx, b)
	if err != nil {
		return err
	}
	endereco, err := celular.EnderecoDaPonte(dados)
	if err != nil {
		return err
	}
	if endereco == "" {
		endereco = "nenhuma"
	}
	fmt.Printf("\n  Ponte: %s\n  Chave pública deste painel, para a lista da ponte:\n  %s\n\n  Mudou agora? Feche o painel e abra de novo.\n\n", endereco, chave)
	return nil
}

func lerLinha() string {
	l, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	return strings.TrimRight(l, "\r\n")
}

// conectar troca o código de uso único pela chave e guarda num arquivo.
func conectar(ctx context.Context, codigo, endereco, porta, em string) error {
	if endereco == "" {
		endereco = ambiente("PAINEL_ENDERECO", "http://127.0.0.1:"+porta)
	}
	c, nome, err := agente.Conectar(ctx, endereco, codigo)
	if err != nil {
		return err
	}
	return guardarLigacao(ctx, c, nome, em)
}

// agenteLocal cria a chave direto no banco. Quem roda este comando já tem os
// arquivos do painel na mão, então o código não protegeria nada.
func agenteLocal(ctx context.Context, dados, nome, porta, em string) error {
	b, err := banco.Abrir(ctx, dados)
	if err != nil {
		return err
	}
	defer b.Fechar() //nolint:errcheck // encerrando
	a, chave, err := contas.Novo(b).CriarAgente(ctx, nome, em)
	if errors.Is(err, contas.ErrNomeEmUso) && em != "" {
		// Já ligado neste computador e faltou só registrar o MCP: aproveita a chave.
		if c, e := agente.Abrir(nome); e == nil && c.Pedir(ctx, "GET", "/eu", nil, nil) == nil {
			return guardarLigacao(ctx, c, nome, em)
		}
		return fmt.Errorf("%w Se foi neste computador, ligue o painel e rode de novo. Se não, use outro nome ou remova a antiga em Conexões MCP", err)
	}
	if err != nil {
		return err
	}
	return guardarLigacao(ctx, &agente.Cliente{Endereco: "http://127.0.0.1:" + porta, Chave: chave, HTTP: &http.Client{Timeout: 3 * time.Second}}, a.Nome, em)
}

func guardarLigacao(ctx context.Context, c *agente.Cliente, nome, em string) error {
	arq, err := c.Guardar(nome)
	if err != nil {
		return err
	}
	curto := strings.TrimSuffix(filepath.Base(arq), ".json")
	// Usa a chave uma vez, para a tela já mostrar "Conectado". Se o painel estiver
	// desligado, isso acontece na primeira pergunta.
	_ = c.Pedir(ctx, "GET", "/eu", nil, nil)
	eu, err := os.Executable()
	if err != nil {
		eu = "painel"
	}
	if em == "claude" || em == "codex" {
		if err := registrarMCP(ctx, em, eu, curto); err != nil {
			fmt.Fprintf(os.Stderr, "\n  A chave está guardada, mas não consegui registrar o MCP: %v\n  Rode o comando abaixo.\n", err)
		} else {
			fmt.Printf("\n  Pronto. O MCP \"painel\" está no %s, para todas as conversas novas.\n  Para testar, abra uma conversa e peça: \"me pergunte uma coisa de teste pelo painel\".\n\n", map[string]string{"claude": "Claude Code", "codex": "Codex"}[em])
			return nil
		}
	}
	eu = `"` + eu + `"`
	fmt.Printf("\n  %s está ligado. A chave ficou em %s\n\n", nome, arq)
	fmt.Printf("  Falta contar para o agente. Escolha o seu:\n\n")
	fmt.Printf("  Claude Code\n    claude mcp add --scope user painel \"--\" %s mcp -agente %s\n\n", eu, curto)
	fmt.Printf("  Codex\n    codex mcp add painel \"--\" %s mcp -agente %s\n\n", eu, curto)
	fmt.Printf("  Outro que usa MCP: comando %s, com os argumentos mcp -agente %s\n", eu, curto)
	fmt.Printf("  Sem MCP: %s perguntar, esperar e andamento, com -agente %s\n\n", eu, curto)
	return nil
}

// registrarMCP põe o painel na lista de servidores MCP do programa. Uma entrada
// "painel" que não seja nossa fica como está.
func registrarMCP(ctx context.Context, em, eu, ligacao string) error {
	programa, err := exec.LookPath(em)
	if err != nil {
		return fmt.Errorf("não achei o comando %s neste computador", em)
	}
	rodar := func(args ...string) (string, error) {
		b, err := chamar(ctx, programa, args...).CombinedOutput()
		return strings.TrimSpace(string(b)), err
	}
	if atual, err := rodar("mcp", "get", "painel"); err == nil {
		if !strings.Contains(strings.ToLower(atual), "painel.exe") && !strings.Contains(atual, eu) {
			return errors.New("já existe um MCP chamado painel, de outra coisa")
		}
		tirar := []string{"mcp", "remove", "painel"}
		if em == "claude" {
			tirar = append(tirar, "--scope", "user")
		}
		if s, err := rodar(tirar...); err != nil {
			return errors.New(s)
		}
	}
	por := []string{"mcp", "add", "painel", "--", eu, "mcp", "-agente", ligacao}
	if em == "claude" {
		por = []string{"mcp", "add", "--scope", "user", "painel", "--", eu, "mcp", "-agente", ligacao}
	}
	if s, err := rodar(por...); err != nil {
		return errors.New(s)
	}
	return nil
}

func lerJSON(soltos []string) ([]byte, error) {
	if len(soltos) > 0 && soltos[0] != "-" {
		return os.ReadFile(soltos[0])
	}
	if e, err := os.Stdin.Stat(); err == nil && e.Mode()&os.ModeCharDevice != 0 {
		return nil, errors.New("mande o JSON pela entrada padrão ou diga o arquivo")
	}
	return io.ReadAll(io.LimitReader(os.Stdin, 4<<20))
}

func mostrar(v any) {
	e := json.NewEncoder(os.Stdout)
	e.SetEscapeHTML(false)
	e.Encode(v) //nolint:errcheck // saída fechada não tem o que fazer
}

func comoAgente(ctx context.Context, comando string, soltos []string, nome string, prazo time.Duration, todas bool) error {
	c, err := agente.Abrir(nome)
	if err != nil {
		return err
	}
	switch comando {
	case "mcp":
		c.PorProcesso()
		log.SetOutput(os.Stderr) // a saída padrão é do protocolo
		err := agente.ServidorMCP(c, marca.Atual.Nome, versao).Run(ctx, &mcp.StdioTransport{})
		if ctx.Err() != nil || errors.Is(err, io.EOF) {
			return nil
		}
		return err

	case "perguntar":
		b, err := lerJSON(soltos)
		if err != nil {
			return err
		}
		b = []byte(strings.TrimPrefix(string(b), "\ufeff")) // o PowerShell às vezes põe
		var lista []map[string]any
		if json.Unmarshal(b, &lista) != nil {
			var uma map[string]any
			if err := json.Unmarshal(b, &uma); err != nil {
				return fmt.Errorf("o JSON não está certo: %w", err)
			}
			lista = []map[string]any{uma}
		}
		falhas := 0
		for i, p := range lista {
			r, err := c.Perguntar(ctx, p)
			if err != nil {
				falhas++
				mostrar(map[string]any{"erro": err.Error(), "posicao": i, "titulo": p["titulo"]})
				continue
			}
			mostrar(r)
		}
		if falhas > 0 {
			return saidaCom{1, fmt.Sprintf("%d de %d perguntas não entraram.", falhas, len(lista))}
		}
		return nil

	case "atualizar":
		if len(soltos) < 1 {
			return errors.New("escreva assim: painel atualizar ID arquivo.json")
		}
		b, err := lerJSON(soltos[1:])
		if err != nil {
			return err
		}
		var p map[string]any
		if err := json.Unmarshal([]byte(strings.TrimPrefix(string(b), "\ufeff")), &p); err != nil {
			return fmt.Errorf("o JSON não está certo: %w", err)
		}
		r, err := c.Atualizar(ctx, soltos[0], p)
		if err != nil {
			return err
		}
		mostrar(r)
		return nil

	case "retirar":
		if len(soltos) < 2 {
			return errors.New(`escreva assim: painel retirar ID "por que não precisa mais"`)
		}
		return c.Pedir(ctx, "POST", "/perguntas/"+soltos[0]+"/retirar", map[string]string{"motivo": strings.Join(soltos[1:], " ")}, nil)

	case "andamento":
		if len(soltos) < 3 {
			return errors.New(`escreva assim: painel andamento "Nome da frente" rodando "o que está acontecendo"`)
		}
		return c.Pedir(ctx, "PUT", "/andamento", map[string]string{"frente": soltos[0], "estado": soltos[1], "texto": strings.Join(soltos[2:], " "), "conversa": c.Conversa}, nil)

	case "assumir":
		if len(soltos) != 1 {
			return errors.New(`escreva assim: painel assumir "Nome da frente"`)
		}
		var r json.RawMessage
		if err := c.Pedir(ctx, "POST", "/assumir", map[string]string{"frente": soltos[0], "conversa": c.Conversa}, &r); err != nil {
			return err
		}
		mostrar(r)
		return nil

	case "respostas":
		r, err := c.Buscar(ctx, soltos, nil, 0)
		if err != nil {
			return err
		}
		mostrar(r)
		return c.Confirmar(ctx, idsDe(r.Respostas))
	}
	return esperar(ctx, c, soltos, prazo, todas)
}

func idsDe(rs []json.RawMessage) []string {
	var ids []string
	for _, r := range rs {
		var x struct{ Resposta string }
		if json.Unmarshal(r, &x) == nil && x.Resposta != "" {
			ids = append(ids, x.Resposta)
		}
	}
	return ids
}

// esperar segura o terminal até a resposta chegar. Rodando em segundo plano, o
// fim do comando é o que acorda o agente.
func esperar(ctx context.Context, c *agente.Cliente, ids []string, prazo time.Duration, todas bool) error {
	fim := time.Now().Add(prazo)
	quedas := 0
	lidas := map[string]bool{}
	for {
		falta := time.Until(fim)
		if falta <= 0 {
			return saidaCom{3, "Ninguém respondeu no prazo. Silêncio não é sim."}
		}
		r, err := c.Buscar(ctx, ids, nil, max(time.Second, min(falta, 50*time.Second)))
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var nao *agente.Recusado
		if err != nil && (errors.As(err, &nao) && nao.Codigo < 500 && nao.Codigo != 429) {
			return err
		}
		if err != nil { // painel reiniciando ou rede fora: insiste até o prazo
			quedas++
			if quedas == 1 {
				fmt.Fprintln(os.Stderr, err.Error()+". Continuo tentando.")
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(min(time.Duration(quedas)*2*time.Second, 30*time.Second)):
			}
			continue
		}
		quedas = 0
		for _, x := range r.Respostas {
			mostrar(x)
		}
		if len(r.Respostas) > 0 {
			if err := c.Confirmar(ctx, idsDe(r.Respostas)); err != nil {
				fmt.Fprintln(os.Stderr, "Não consegui confirmar a leitura. A resposta pode aparecer de novo, marcada como repetida.")
			}
		}
		for _, x := range r.Respostas {
			var y struct{ Pergunta string }
			json.Unmarshal(x, &y) //nolint:errcheck // veio do painel
			lidas[y.Pergunta] = true
		}
		faltam := pendentes(r.Esperando, lidas)
		if len(r.Respostas) > 0 && (!todas || faltam == 0) {
			return nil
		}
		if faltam == 0 {
			if len(r.Esperando) == 0 {
				return semPergunta(ctx, c)
			}
			for _, x := range r.Esperando { // já lidas antes: mostra de novo o que foi dito
				mostrar(x)
			}
			return nil
		}
	}
}

// semPergunta explica onde estão as perguntas deste agente, se houver alguma.
// Sem isto, trocar de pasta parecia ter perdido tudo.
func semPergunta(ctx context.Context, c *agente.Cliente) error {
	var todas []struct{ ID, Frente, Conversa string }
	texto := "Não há pergunta esperando nesta conversa (" + c.Conversa + ")."
	if c.Pedir(ctx, "GET", "/perguntas", nil, &todas) == nil && len(todas) > 0 {
		vistas := map[string]bool{}
		texto += "\nHá em outra:"
		for _, x := range todas {
			if !vistas[x.Conversa] {
				vistas[x.Conversa] = true
				texto += fmt.Sprintf("\n  %s, na frente %s, como %s", x.Conversa, x.Frente, x.ID)
			}
		}
		texto += "\nPara esperar por uma, diga o id. Para trazer a frente toda: painel assumir \"nome da frente\""
	}
	return saidaCom{4, texto}
}

// pendentes conta as perguntas que ainda podem trazer uma resposta nova.
func pendentes(esperando []json.RawMessage, lidas map[string]bool) int {
	n := 0
	for _, e := range esperando {
		var x struct {
			ID, Estado string
			Ja         *struct{} `json:"resposta_ja_entregue"`
		}
		json.Unmarshal(e, &x) //nolint:errcheck // veio do painel
		if x.Estado != "retirada" && x.Ja == nil && !lidas[x.ID] {
			n++
		}
	}
	return n
}
