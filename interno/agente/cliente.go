// Package agente é o lado de quem pergunta: o cliente HTTP, as ferramentas MCP
// e os comandos de terminal usam o mesmo caminho.
package agente

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Cliente fala com o painel usando a chave do agente.
type Cliente struct {
	Endereco string `json:"endereco"`
	Chave    string `json:"chave"`
	// Conversa identifica quem perguntou, para a resposta voltar para o lugar certo.
	Conversa string       `json:"-"`
	HTTP     *http.Client `json:"-"`
	// SemArquivos impede ler imagem do disco (servidor MCP por HTTP).
	SemArquivos bool `json:"-"`
}

// Recusado é um não do painel, em palavras.
type Recusado struct {
	Codigo int
	Texto  string
}

func (e *Recusado) Error() string { return e.Texto }

// Pasta onde ficam a configuração e, por padrão, os dados.
func Pasta() string {
	if p := os.Getenv("PAINEL_PASTA"); p != "" {
		return p
	}
	return PastaPadrao()
}

// PastaPadrao é a pasta de quem não escolheu outra.
func PastaPadrao() string {
	casa, err := os.UserHomeDir()
	if err != nil {
		return ".painel-decisoes"
	}
	return filepath.Join(casa, ".painel-decisoes")
}

// Arquivo da ligação de um agente. O nome separa Claude, Codex e outros.
func Arquivo(nome string) string {
	limpo := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' {
			return r
		}
		return '-'
	}, strings.ToLower(nome))
	return filepath.Join(Pasta(), "agentes", limpo+".json")
}

// unicoLigado acha a ligação sozinho quando só há uma neste computador.
func unicoLigado() (string, error) {
	achados, _ := filepath.Glob(filepath.Join(Pasta(), "agentes", "*.json"))
	var nomes []string
	for _, a := range achados {
		nomes = append(nomes, strings.TrimSuffix(filepath.Base(a), ".json"))
	}
	switch len(nomes) {
	case 0:
		return "", errors.New("nenhum agente está ligado neste computador. No painel, abra Conexões MCP")
	case 1:
		return nomes[0], nil
	}
	return "", errors.New("há mais de um agente ligado aqui. Diga qual: -agente " + strings.Join(nomes, " ou -agente "))
}

// Abrir lê a ligação das variáveis de ambiente ou do arquivo.
func Abrir(nome string) (*Cliente, error) {
	c := &Cliente{Endereco: os.Getenv("PAINEL_ENDERECO"), Chave: os.Getenv("PAINEL_CHAVE_AGENTE")}
	if c.Chave == "" {
		if nome == "" {
			nome = os.Getenv("PAINEL_AGENTE")
		}
		if nome == "" {
			var err error
			if nome, err = unicoLigado(); err != nil {
				return nil, err
			}
		}
		b, err := os.ReadFile(Arquivo(nome))
		if errors.Is(err, os.ErrNotExist) {
			return nil, errors.New("não achei esse agente neste computador. No painel, abra Conexões MCP")
		}
		if err != nil {
			return nil, err
		}
		// O endereço vem junto da chave: uma variável trocada não pode mandar a
		// chave guardada para outro lugar.
		if err := json.Unmarshal(b, c); err != nil {
			return nil, fmt.Errorf("o arquivo %s está estragado: %w", Arquivo(nome), err)
		}
	}
	if c.Endereco == "" {
		c.Endereco = "http://127.0.0.1:4785"
	}
	if err := c.conferirEndereco(); err != nil {
		return nil, err
	}
	c.Conversa = conversaPadrao()
	c.HTTP = &http.Client{Timeout: 75 * time.Second}
	return c, nil
}

// Conectar troca o código de uso único pela chave do agente.
func Conectar(ctx context.Context, endereco, codigo string) (*Cliente, string, error) {
	c := &Cliente{Endereco: endereco, HTTP: &http.Client{Timeout: 20 * time.Second}}
	if err := c.conferirEndereco(); err != nil {
		return nil, "", err
	}
	var r struct{ Nome, Chave string }
	if err := c.Pedir(ctx, "POST", "/ligar", map[string]string{"codigo": codigo}, &r); err != nil {
		return nil, "", err
	}
	c.Chave = r.Chave
	return c, r.Nome, nil
}

func (c *Cliente) conferirEndereco() error {
	u, err := url.Parse(c.Endereco)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return errors.New("o endereço do painel precisa começar com http:// ou https://")
	}
	// localhost também é [::1], onde outro programa poderia atender no lugar do
	// painel e ficar com a chave. O painel só escuta em 127.0.0.1.
	if u.Hostname() == "localhost" && u.Scheme == "http" {
		u.Host = strings.Replace(u.Host, "localhost", "127.0.0.1", 1)
		c.Endereco = u.String()
	}
	if h := u.Hostname(); u.Scheme == "http" && h != "localhost" && h != "127.0.0.1" && h != "::1" {
		return errors.New("fora deste computador, o endereço do painel precisa ser https://, senão a chave viaja aberta")
	}
	return nil
}

// Guardar escreve a ligação num arquivo que só o usuário lê.
func (c *Cliente) Guardar(nome string) (string, error) {
	a := Arquivo(nome)
	if err := os.MkdirAll(filepath.Dir(a), 0o700); err != nil {
		return "", err
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	return a, os.WriteFile(a, append(b, '\n'), 0o600)
}

// conversaPadrao usa a identificação que o próprio agente expõe. A pasta entra
// só para a pessoa reconhecer.
func conversaPadrao() string {
	if v := os.Getenv("PAINEL_CONVERSA"); v != "" {
		return v
	}
	pasta := "terminal"
	if d, err := os.Getwd(); err == nil {
		pasta = filepath.Base(d)
	}
	if r := []rune(pasta); len(r) > 40 {
		pasta = string(r[:40])
	}
	for _, nome := range []string{"CLAUDE_CODE_SESSION_ID", "CODEX_THREAD_ID", "CODEX_SESSION_ID", "GEMINI_SESSION_ID"} {
		if v := os.Getenv(nome); len(v) >= 8 {
			return pasta + " " + v[:8]
		}
	}
	return pasta
}

// PorProcesso separa conversas abertas na mesma pasta quando o agente não conta
// quem é: sem isto, uma leria a resposta da outra.
func (c *Cliente) PorProcesso() {
	for _, nome := range []string{"PAINEL_CONVERSA", "CLAUDE_CODE_SESSION_ID", "CODEX_THREAD_ID", "CODEX_SESSION_ID", "GEMINI_SESSION_ID"} {
		if os.Getenv(nome) != "" {
			return
		}
	}
	c.Conversa += fmt.Sprintf(" %04x", os.Getpid()&0xffff)
}

// Pedir faz uma chamada e põe a resposta em saida, se houver.
func (c *Cliente) Pedir(ctx context.Context, metodo, rota string, corpo, saida any) error {
	var r io.Reader
	tipo := "application/json"
	switch v := corpo.(type) {
	case nil:
	case []byte:
		r, tipo = bytes.NewReader(v), "application/octet-stream"
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, metodo, strings.TrimRight(c.Endereco, "/")+"/agente/v1"+rota, r)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Chave)
	if r != nil {
		req.Header.Set("Content-Type", tipo)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		var u *url.Error
		if errors.As(err, &u) {
			err = u.Err
		}
		return fmt.Errorf("o painel não respondeu em %s: %w", c.Endereco, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		var f struct{ Erro string }
		if json.Unmarshal(b, &f) != nil || f.Erro == "" {
			f.Erro = fmt.Sprintf("o painel respondeu %d", resp.StatusCode)
		}
		return &Recusado{resp.StatusCode, f.Erro}
	}
	if saida == nil || len(b) == 0 {
		return nil
	}
	return json.Unmarshal(b, saida)
}

// comImagens envia os arquivos citados e troca o caminho pelo id.
func (c *Cliente) comImagens(ctx context.Context, p map[string]any) error {
	lista, ok := p["imagens"].([]any)
	if !ok {
		return nil
	}
	for i, v := range lista {
		nome, ok := v.(string)
		if !ok {
			return &Recusado{422, "imagens é uma lista de caminhos."}
		}
		if strings.HasPrefix(nome, "i-") && len(nome) == 10 {
			continue
		}
		if c.SemArquivos {
			return &Recusado{422, "Por este caminho o painel não lê seu disco. Envie a imagem com: POST /agente/v1/imagens, e use o id que voltar."}
		}
		// Caminho de rede faria o Windows mandar a credencial do usuário.
		if n := strings.ReplaceAll(nome, "/", `\`); strings.HasPrefix(n, `\\`) || strings.HasPrefix(n, `\?`) {
			return &Recusado{422, "Copie a imagem para este computador antes: caminho de rede não é lido."}
		}
		b, err := os.ReadFile(nome)
		if err != nil {
			return &Recusado{422, "Não consegui abrir a imagem " + nome}
		}
		if http.DetectContentType(b) == "application/octet-stream" || !strings.HasPrefix(http.DetectContentType(b), "image/") {
			return &Recusado{422, "O arquivo " + nome + " não é imagem."}
		}
		var r struct{ ID string }
		if err := c.Pedir(ctx, "POST", "/imagens", b, &r); err != nil {
			return err
		}
		lista[i] = r.ID
	}
	return nil
}

// Perguntar aceita os campos em JSON, já com caminhos de imagem.
func (c *Cliente) Perguntar(ctx context.Context, p map[string]any) (json.RawMessage, error) {
	if err := c.comImagens(ctx, p); err != nil {
		return nil, err
	}
	if v, _ := p["conversa"].(string); v == "" {
		p["conversa"] = c.Conversa
	}
	var r json.RawMessage
	return r, c.Pedir(ctx, "POST", "/perguntas", p, &r)
}

// Atualizar muda só os campos enviados.
func (c *Cliente) Atualizar(ctx context.Context, id string, p map[string]any) (json.RawMessage, error) {
	if err := c.comImagens(ctx, p); err != nil {
		return nil, err
	}
	var r json.RawMessage
	return r, c.Pedir(ctx, "PUT", "/perguntas/"+url.PathEscape(id), p, &r)
}

// Respostas é o que volta de uma busca.
type Respostas struct {
	Respostas []json.RawMessage `json:"respostas"`
	Esperando []json.RawMessage `json:"esperando"`
	Aviso     string            `json:"aviso,omitempty"`
}

// Buscar pega as respostas prontas, esperando até o prazo se não houver nenhuma.
func (c *Cliente) Buscar(ctx context.Context, ids, confirmar []string, espera time.Duration) (Respostas, error) {
	var r Respostas
	corpo := map[string]any{"ids": ids, "confirmar": confirmar, "conversa": c.Conversa, "espera_s": int(espera.Seconds())}
	return r, c.Pedir(ctx, "POST", "/respostas", corpo, &r)
}

// Confirmar avisa que a resposta chegou inteira.
func (c *Cliente) Confirmar(ctx context.Context, ids []string) error {
	return c.Pedir(ctx, "POST", "/respostas/confirmar", map[string]any{"ids": ids}, nil)
}
