package servidor

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/flavio-cesar/aval/interno/celular"
	rua "github.com/flavio-cesar/aval/interno/ponte"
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

func ligarCentral(t *testing.T, m *mesa) *celular.Central {
	t.Helper()
	t.Setenv("PAINEL_CELULAR_ENDERECO", "127.0.0.1")
	var err error
	if m.s, err = Novo(Opcoes{Banco: m.b, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Hosts: []string{"127.0.0.1"}, PortaCelular: portaLivre(t)}); err != nil {
		t.Fatal(err)
	}
	c := m.s.Celular()
	c.Escuta = "127.0.0.1"
	ctx, parar := context.WithCancel(t.Context())
	fim := make(chan struct{})
	go func() { defer close(fim); m.s.Trabalhar(ctx) }()
	h := &http.Server{Handler: m.s, ConnContext: Contexto}
	go h.Serve(c)
	t.Cleanup(func() { parar(); <-fim; h.Close() })
	return c
}

// parearNovo faz como o aplicativo atual: o token nasce no celular.
func (a *aparelhoTeste) parearNovo(token string) string {
	a.t.Helper()
	h := sha256.Sum256([]byte(token))
	resumo := base64.RawURLEncoding.EncodeToString(h[:])
	_, _, l := a.falar("PAREAR " + a.conta("celular", resumo) + " " + base64.RawURLEncoding.EncodeToString([]byte("Moto")) + " " + resumo)
	if p := strings.Fields(l); len(p) == 3 && p[0] == "OK" {
		if p[2] != a.conta("painel", resumo) {
			a.t.Fatal("o painel não provou que é o painel")
		}
		a.token = token
		return "OK"
	}
	return l
}

// A resposta se perdeu, ou a tela caiu logo depois de ligar: repetir com o mesmo
// código tem de funcionar no mesmo celular, e só nele.
func TestCelularRepeteOMesmoCodigo(t *testing.T) {
	m := montar(t)
	c := ligarCentral(t, m)
	v, err := c.Convidar(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	a := lerConvite(t, v.Texto)
	for range 3 {
		if l := a.parearNovo("token-do-celular"); l != "OK" {
			t.Fatalf("a tentativa repetida devolveu %q", l)
		}
	}
	xs, _ := c.Aparelhos(t.Context())
	if len(xs) != 1 {
		t.Fatalf("repetir criou %d celulares", len(xs))
	}
	if _, _, l := a.falar("TELA " + a.token); !strings.HasPrefix(l, "OK ") {
		t.Fatalf("tela: %q", l)
	}
	if l := a.parearNovo("token-de-outro"); l != "NAO usado" {
		t.Fatalf("outro celular com o código usado: %q", l)
	}
	if err := c.Desligar(t.Context(), xs[0].ID); err != nil {
		t.Fatal(err)
	}
	if l := a.parearNovo("token-do-celular"); l == "OK" {
		t.Fatal("o celular desligado voltou com o código velho")
	}
}

// Se guardar o celular falha, o código continua valendo; e o motivo chega.
func TestCelularFalhaNaoGastaOCodigo(t *testing.T) {
	m := montar(t)
	c := ligarCentral(t, m)
	v, err := c.Convidar(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	a := lerConvite(t, v.Texto)
	mexer := func(q string) {
		if _, err := m.b.Escrita.ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	mexer(`CREATE TRIGGER trava BEFORE INSERT ON celulares BEGIN SELECT RAISE(ABORT,'disco'); END`)
	if l := a.parearNovo("x"); l != "NAO painel" {
		t.Fatalf("falha do painel: %q", l)
	}
	if a.parear() {
		t.Fatal("ligou sem guardar")
	}
	mexer(`DROP TRIGGER trava`)
	certo := a.codigo
	a.codigo = "AAAAAAAAAA"
	if l := a.parearNovo("x"); l != "NAO errado" {
		t.Fatalf("código errado: %q", l)
	}
	a.codigo = certo
	mexer(`UPDATE celular_codigo SET ate=1`)
	// Vencido, a porta fecha sozinha em até 2 s: a pergunta vem antes disso.
	if l := a.parearNovo("x"); l != "NAO vencido" && l != "" {
		t.Fatalf("vencido: %q", l)
	}
	mexer(fmt.Sprintf(`UPDATE celular_codigo SET ate=%d`, time.Now().Add(time.Minute).UnixMilli()))
	time.Sleep(2300 * time.Millisecond)
	if l := a.parearNovo("x"); l != "OK" {
		t.Fatalf("o código se perdeu numa falha: %q", l)
	}
}

// Fora de casa: liga, lê e recebe aviso só pela ponte, e volta quando ela cai.
func TestPelaPonte(t *testing.T) {
	m := montar(t)
	endereco := "127.0.0.1:" + portaLivre(t)
	if err := celular.UsarPonte(m.b.Pasta, endereco); err != nil {
		t.Fatal(err)
	}
	chave, err := celular.ChaveDaPonte(t.Context(), m.b)
	if err != nil {
		t.Fatal(err)
	}
	subir := func() func() {
		s, err := rua.Nova(slog.New(slog.NewTextHandler(io.Discard, nil)), []string{chave})
		if err != nil {
			t.Fatal(err)
		}
		l, err := net.Listen("tcp", endereco)
		if err != nil {
			t.Fatal(err)
		}
		ctx, parar := context.WithCancel(t.Context())
		fim := make(chan struct{})
		go func() { defer close(fim); s.Atender(ctx, l) }()
		return func() { parar(); <-fim }
	}
	derrubar := subir()
	c := ligarCentral(t, m)
	v, err := c.Convidar(t.Context())
	if err != nil || !v.PelaPonte {
		t.Fatal("o convite saiu sem a ponte", err)
	}
	a := lerConvite(t, v.Texto)
	a.lerPonte(v.Texto)
	if l := a.parearNovo("token-da-rua"); l != "OK" {
		t.Fatalf("ligar pela ponte: %q", l)
	}
	saude := func() error {
		n, r, l := a.falar("TELA " + a.token)
		if !strings.Contains(l, "ponte="+endereco+"/") {
			return fmt.Errorf("tela: %q", l)
		}
		fmt.Fprint(n, "GET /saude HTTP/1.1\r\nHost: 127.0.0.1:47850\r\n\r\n")
		resp, err := http.ReadResponse(r, nil)
		if err != nil || resp.StatusCode != 200 {
			return fmt.Errorf("saude: %v", err)
		}
		return nil
	}
	for range 20 { // mais do que as conexões prontas
		if err := saude(); err != nil {
			t.Fatal(err)
		}
	}
	_, avisos, _ := a.falar("AVISOS " + a.token + " 0")
	if _, err := avisos.ReadString('\n'); err != nil {
		t.Fatal("aviso pela ponte", err)
	}
	derrubar()
	if x := a.bater(); x == "OK" {
		t.Fatal("a ponte caiu e ainda atende")
	}
	defer subir()()
	for i := 0; ; i++ { // o painel volta sozinho
		if a.bater() == "OK" {
			break
		}
		if i > 60 {
			t.Fatal("o painel não voltou para a ponte")
		}
		time.Sleep(200 * time.Millisecond)
	}
	if err := saude(); err != nil {
		t.Fatal(err)
	}
	// Sala inventada não chega a painel nenhum.
	a.sala = base64.RawURLEncoding.EncodeToString(make([]byte, 16))
	if x := a.bater(); x != "" {
		t.Fatalf("sala inventada: %q", x)
	}
}

func (a *aparelhoTeste) lerPonte(texto string) {
	b := decodificar(a.t, texto)
	i := 45 + int(b[44])*4
	i += 1 + int(b[i])
	k := int(b[i])
	a.ponte = string(b[i+1 : i+1+k])
	a.sala = base64.RawURLEncoding.EncodeToString(b[i+1+k : i+1+k+16])
}

// bater na ponte e ver o que ela diz.
func (a *aparelhoTeste) bater() string {
	n, err := net.DialTimeout("tcp", a.ponte, time.Second)
	if err != nil {
		return "fechada"
	}
	defer n.Close()
	n.SetDeadline(time.Now().Add(10 * time.Second))
	fmt.Fprintf(n, "CELULAR %s\n", a.sala)
	l, _ := bufio.NewReader(n).ReadString('\n')
	return strings.TrimSpace(l)
}

// discar vai direto ou pela ponte, e só depois começa a parte cifrada.
func (a *aparelhoTeste) discar(regras *tls.Config) (*tls.Conn, error) {
	if a.ponte == "" {
		return tls.Dial("tcp", "127.0.0.1:"+a.porta, regras)
	}
	n, err := net.Dial("tcp", a.ponte)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(n, "CELULAR %s\n", a.sala)
	b := make([]byte, 3)
	if _, err := io.ReadFull(n, b); err != nil || string(b) != "OK\n" {
		return nil, fmt.Errorf("ponte: %q %v", b, err)
	}
	return tls.Client(n, regras), nil
}
