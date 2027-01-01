package servidor

import (
	"bufio"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// aparelho imita o aplicativo: lê o convite, confere o painel e fala por ele.
type aparelhoTeste struct {
	t       *testing.T
	porta   string
	digital []byte
	codigo  string
	token   string
	ponte   string // vazio: fala direto
	sala    string
}

func decodificar(t *testing.T, texto string) []byte {
	t.Helper()
	b, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.TrimPrefix(texto, "PAINEL1"))
	if err != nil || len(b) < 50 {
		t.Fatalf("convite ilegível: %q %v", texto, err)
	}
	if conta := sha256.Sum256(b[:len(b)-3]); string(conta[:3]) != string(b[len(b)-3:]) {
		t.Fatal("a conta do convite não fecha")
	}
	return b
}

func lerConvite(t *testing.T, texto string) *aparelhoTeste {
	t.Helper()
	b := decodificar(t, texto)
	return &aparelhoTeste{t: t, codigo: string(b[:10]), digital: b[10:42], porta: fmt.Sprint(binary.BigEndian.Uint16(b[42:44]))}
}

func (a *aparelhoTeste) falar(linha string) (net.Conn, *bufio.Reader, string) {
	a.t.Helper()
	n, err := a.discar(&tls.Config{InsecureSkipVerify: true, VerifyPeerCertificate: func(c [][]byte, _ [][]*x509.Certificate) error {
		if h := sha256.Sum256(c[0]); !hmac.Equal(h[:], a.digital) {
			return errors.New("outro painel")
		}
		return nil
	}})
	if err != nil {
		a.t.Fatal(err)
	}
	a.t.Cleanup(func() { n.Close() })
	n.SetDeadline(time.Now().Add(5 * time.Second))
	fmt.Fprintln(n, linha)
	r := bufio.NewReader(n)
	l, _ := r.ReadString('\n')
	return n, r, strings.TrimSpace(l)
}

func (a *aparelhoTeste) conta(quem, extra string) string {
	m := hmac.New(sha256.New, []byte(a.codigo))
	m.Write([]byte(quem))
	m.Write(a.digital)
	m.Write([]byte(extra))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (a *aparelhoTeste) parear() bool {
	a.t.Helper()
	_, _, l := a.falar("PAREAR " + a.conta("celular", "") + " " + base64.RawURLEncoding.EncodeToString([]byte("Moto da Rafa")))
	p := strings.Fields(l)
	if len(p) != 3 {
		return false
	}
	if p[2] != a.conta("painel", p[1]) {
		a.t.Fatal("o painel não provou que é o painel")
	}
	a.token = p[1]
	return true
}

func TestCelular(t *testing.T) {
	m := montar(t)
	vaga, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, porta, _ := net.SplitHostPort(vaga.Addr().String())
	vaga.Close()
	t.Setenv("PAINEL_CELULAR_ENDERECO", "127.0.0.1")
	if m.s, err = Novo(Opcoes{Banco: m.b, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Hosts: []string{"127.0.0.1"}, PortaCelular: porta}); err != nil {
		t.Fatal(err)
	}
	c := m.s.Celular()
	c.Escuta = "127.0.0.1"
	m.s.motor.Junta = 0
	ctx, parar := context.WithCancel(t.Context())
	fim := make(chan struct{})
	go func() { defer close(fim); m.s.Trabalhar(ctx) }()
	h := &http.Server{Handler: m.s, ConnContext: Contexto}
	go h.Serve(c)
	defer func() { parar(); <-fim; h.Close() }()

	time.Sleep(200 * time.Millisecond)
	if n, err := net.Dial("tcp", "127.0.0.1:"+porta); err == nil {
		n.Close()
		t.Fatal("a porta abriu sem ninguém pedir")
	}
	v, err := c.Convidar(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if png, err := v.PNG(); err != nil || len(png) < 500 {
		t.Fatal("imagem do QR Code", err)
	}
	a := lerConvite(t, v.Texto)
	if a.codigo != strings.ReplaceAll(v.Codigo, "-", "") {
		t.Fatal("o código curto não é o mesmo do QR Code")
	}

	// Código errado não entra, e o certo continua valendo.
	certo := a.codigo
	a.codigo = "AAAAAAAAAA"
	if a.parear() {
		t.Fatal("entrou com código errado")
	}
	a.codigo = certo
	if !a.parear() {
		t.Fatal("o código certo não entrou")
	}
	if a.parear() {
		t.Fatal("o código serviu duas vezes")
	}
	outro := *a
	outro.token = strings.Repeat("A", 43)
	if _, _, l := outro.falar("TELA " + outro.token); l != "NAO" {
		t.Fatalf("token inventado: %q", l)
	}

	// Daqui em diante é HTTP comum, e continua pedindo a senha.
	n, r, l := a.falar("TELA " + a.token)
	if !strings.HasPrefix(l, "OK ") {
		t.Fatalf("tela: %q", l)
	}
	pedir := func(rota string) int {
		fmt.Fprintf(n, "GET %s HTTP/1.1\r\nHost: 127.0.0.1:47850\r\n\r\n", rota)
		resp, err := http.ReadResponse(r, nil)
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(io.Discard, resp.Body)
		return resp.StatusCode
	}
	if x := pedir("/saude"); x != 200 {
		t.Fatal("saude", x)
	}
	if x := pedir("/api/painel"); x != 401 {
		t.Fatalf("sem senha devolveu %d", x)
	}

	// O aviso chega com a pergunta, e quem estava longe recebe o resumo.
	_, avisos, l := a.falar("AVISOS " + a.token + " 0")
	if !strings.HasPrefix(l, "OK ") {
		t.Fatalf("avisos: %q", l)
	}
	ler := func(r *bufio.Reader) (v struct {
		Em    int64
		Aviso *struct{ Titulo, Corpo, URL string }
	}) {
		l, err := r.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		json.Unmarshal([]byte(l), &v)
		return v
	}
	primeiro := ler(avisos)
	if primeiro.Aviso != nil || primeiro.Em == 0 {
		t.Fatal("no primeiro contato não há o que avisar")
	}
	antes := time.Now().UnixMilli() - 1
	m.web.Close()
	m.web = httptest.NewServer(m.s)
	m.pergunta(x{"titulo": "Posso publicar?"})
	if x := ler(avisos); x.Aviso == nil || !strings.Contains(x.Aviso.Corpo, "Posso publicar?") || !strings.HasPrefix(x.Aviso.URL, "/p/") {
		t.Fatalf("aviso: %+v", x.Aviso)
	}
	_, depois, _ := a.falar(fmt.Sprintf("AVISOS %s %d", a.token, antes))
	if x := ler(depois); x.Aviso == nil {
		t.Fatal("quem voltou não recebeu o resumo")
	}

	// Desligar corta na hora o que estava aberto.
	xs, err := c.Aparelhos(ctx)
	if err != nil || len(xs) != 1 || xs[0].Nome != "Moto da Rafa" || !xs[0].Agora {
		t.Fatalf("aparelhos: %+v %v", xs, err)
	}
	if err := c.Desligar(ctx, xs[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := avisos.ReadString('\n'); err == nil {
		t.Fatal("o aviso continuou aberto depois de desligar")
	}
	if _, err := r.ReadByte(); err == nil {
		t.Fatal("a tela continuou aberta depois de desligar")
	}
	// Sem celular nem código, a porta fecha de novo.
	for i := 0; ; i++ {
		n, err := net.DialTimeout("tcp", "127.0.0.1:"+porta, time.Second)
		if err != nil {
			break
		}
		n.Close()
		if i > 40 {
			t.Fatal("a porta ficou aberta sem necessidade")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// Dez erros gastam o código, mesmo com a prova certa depois.
func TestCelularCodigoGasta(t *testing.T) {
	m := montar(t)
	t.Setenv("PAINEL_CELULAR_ENDERECO", "127.0.0.1")
	vaga, _ := net.Listen("tcp", "127.0.0.1:0")
	_, porta, _ := net.SplitHostPort(vaga.Addr().String())
	vaga.Close()
	var err error
	if m.s, err = Novo(Opcoes{Banco: m.b, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), PortaCelular: porta}); err != nil {
		t.Fatal(err)
	}
	c := m.s.Celular()
	c.Escuta = "127.0.0.1"
	ctx, parar := context.WithCancel(t.Context())
	fim := make(chan struct{})
	go func() { defer close(fim); m.s.Trabalhar(ctx) }()
	defer func() { parar(); <-fim }()
	v, err := c.Convidar(ctx)
	if err != nil {
		t.Fatal(err)
	}
	a := lerConvite(t, v.Texto)
	certo := a.codigo
	a.codigo = "ZZZZZZZZZZ"
	for range 10 {
		if a.parear() {
			t.Fatal("entrou com código errado")
		}
	}
	a.codigo = certo
	if a.parear() {
		t.Fatal("o código continuou valendo depois de dez erros")
	}
}

// O convite do agente só sai para quem roda neste computador.
func TestConvitePeloAgente(t *testing.T) {
	m := montar(t)
	r, _ := http.NewRequest("POST", m.web.URL+"/agente/v1/celular", nil)
	r.Header.Set("Authorization", "Bearer "+m.chave)
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 422 { // este painel de teste não tem porta de celular
		t.Fatal(resp.StatusCode)
	}
}
