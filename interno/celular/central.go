package celular

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/flavio-cesar/aval/interno/banco"
	"github.com/flavio-cesar/aval/interno/contas"
	"github.com/flavio-cesar/aval/interno/ponte"
)

var (
	errRecusado = errors.New("recusado")
	b64         = base64.RawURLEncoding
)

// Aparelho ligado por código.
type Aparelho struct {
	ID       int64  `json:"id"`
	Nome     string `json:"nome"`
	CriadoEm int64  `json:"criadoEm"`
	VistoEm  *int64 `json:"vistoEm"`
	// Agora diz se o aplicativo está falando com o painel neste momento.
	Agora bool `json:"agora"`
}

// Central atende os celulares. A porta só abre quando há um código valendo ou
// algum celular ligado; sem isso, o painel continua fechado para a rede.
type Central struct {
	Porta string
	// Escuta é o endereço da porta. Vazio atende em todas as redes da máquina.
	Escuta string
	// Pendente monta o aviso do que chegou enquanto o celular estava longe.
	Pendente func(ctx context.Context, desde int64) (any, bool)
	// Ligou avisa que entrou um aparelho novo.
	Ligou func(nome string)

	b       *banco.Banco
	log     *slog.Logger
	acorda  chan struct{}
	telas   chan net.Conn
	parou   chan struct{}
	vagas   chan struct{}
	mu      sync.Mutex
	digital [32]byte
	aberta  net.Listener
	fora    *Ponto
	parar   context.CancelFunc // encerra a ponte
	falha   string
	ligados map[int64]map[net.Conn]chan []byte // canal nulo: é uma tela, não um aviso
}

// Nova prepara a central.
func Nova(b *banco.Banco, log *slog.Logger, porta string) *Central {
	return &Central{Porta: porta, b: b, log: log, Pendente: func(context.Context, int64) (any, bool) { return nil, false }, Ligou: func(string) {},
		acorda: make(chan struct{}, 1), telas: make(chan net.Conn), parou: make(chan struct{}), vagas: make(chan struct{}, 24), ligados: map[int64]map[net.Conn]chan []byte{}}
}

// Convidar cria um código e espera a porta abrir.
func (c *Central) Convidar(ctx context.Context) (Convite, error) {
	v, err := Convidar(ctx, c.b, c.Porta)
	if err != nil {
		return v, err
	}
	select {
	case c.acorda <- struct{}{}:
	default:
	}
	for range 40 {
		c.mu.Lock()
		aberta, falha := c.aberta != nil, c.falha
		c.mu.Unlock()
		if aberta {
			return v, nil
		}
		if falha != "" {
			return v, contas.Recusa("", falha)
		}
		time.Sleep(50 * time.Millisecond)
	}
	return v, contas.Recusa("", "A porta para o celular não abriu. Feche o painel e abra de novo.")
}

// Aparelhos ligados.
func (c *Central) Aparelhos(ctx context.Context) ([]Aparelho, error) {
	linhas, err := c.b.Leitura.QueryContext(ctx, `SELECT id, nome, criado_em, visto_em FROM celulares ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	saida := []Aparelho{}
	for linhas.Next() {
		var a Aparelho
		if err := linhas.Scan(&a.ID, &a.Nome, &a.CriadoEm, &a.VistoEm); err != nil {
			return nil, err
		}
		c.mu.Lock()
		a.Agora = len(c.ligados[a.ID]) > 0
		c.mu.Unlock()
		saida = append(saida, a)
	}
	return saida, linhas.Err()
}

// Desligar corta um celular na hora, inclusive o que ele tem aberto.
func (c *Central) Desligar(ctx context.Context, id int64) error {
	// O código que ele usou também morre: senão, ele voltaria repetindo.
	if _, err := c.b.Escrita.ExecContext(ctx, `DELETE FROM celular_codigo WHERE usado_por=(SELECT token_hash FROM celulares WHERE id=?)`, id); err != nil {
		return err
	}
	r, err := c.b.Escrita.ExecContext(ctx, `DELETE FROM celulares WHERE id=?`, id)
	if err != nil {
		return err
	}
	c.derrubar(id)
	if n, _ := r.RowsAffected(); n == 0 {
		return contas.ErrNaoAchei
	}
	return nil
}

func (c *Central) derrubar(id int64) {
	c.mu.Lock()
	var fechar []net.Conn
	for x := range c.ligados[id] {
		fechar = append(fechar, x)
	}
	c.mu.Unlock()
	for _, x := range fechar {
		x.Close()
	}
}

type recado struct {
	Em    int64 `json:"em"`
	Aviso any   `json:"aviso,omitempty"`
}

// Avisar manda o aviso aos celulares ligados agora. Com id, só a um deles. Quem
// está longe recebe um resumo quando voltar. Devolve quantos receberam.
func (c *Central) Avisar(id int64, aviso any) int {
	linha, err := json.Marshal(recado{time.Now().UnixMilli(), aviso})
	if err != nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for quem, xs := range c.ligados {
		if id != 0 && quem != id {
			continue
		}
		for _, fila := range xs {
			if fila == nil {
				continue
			}
			select {
			case fila <- linha:
				n++
			default: // conexão travada: ela cai sozinha e o resumo cobre
			}
		}
	}
	return n
}

// Trabalhar abre e fecha a porta conforme a necessidade, até o contexto acabar.
func (c *Central) Trabalhar(ctx context.Context) {
	defer close(c.parou)
	defer c.fechar()
	relogio := time.NewTicker(2 * time.Second)
	defer relogio.Stop()
	for {
		var precisa bool
		err := c.b.Leitura.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM celulares) OR EXISTS(SELECT 1 FROM celular_codigo WHERE ate>? AND usado_por IS NULL)`, time.Now().UnixMilli()).Scan(&precisa)
		if ctx.Err() != nil {
			return
		}
		c.mu.Lock()
		aberta := c.aberta != nil
		c.mu.Unlock()
		switch {
		case err != nil:
			c.log.Error("central do celular", "erro", err)
		case precisa && !aberta:
			c.abrir(ctx)
		case !precisa && aberta:
			c.fechar()
		}
		select {
		case <-ctx.Done():
			return
		case <-relogio.C:
		case <-c.acorda:
		}
	}
}

func (c *Central) abrir(ctx context.Context) {
	cert, err := identidade(ctx, c.b)
	var l net.Listener
	var fora *Ponto
	if err == nil {
		fora, err = pontoDeFora(c.b.Pasta, cert)
	}
	if err == nil {
		l, err = net.Listen("tcp", net.JoinHostPort(c.Escuta, c.Porta))
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		if c.falha == "" {
			c.log.Warn("a porta do celular não abriu", "erro", err)
		}
		c.falha = fmt.Sprintf("A porta %s, usada pelo celular, não abriu. Outro programa pode estar com ela.", c.Porta)
		return
	}
	c.aberta, c.falha, c.digital = l, "", resumo(cert.Certificate[0])
	c.fora = fora
	regras := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12, SessionTicketsDisabled: true}
	go func() {
		for {
			n, err := l.Accept()
			if err != nil {
				if errors.Is(err, net.ErrClosed) {
					return
				}
				time.Sleep(100 * time.Millisecond)
				continue
			}
			c.receber(ctx, n, regras)
		}
	}()
	if fora != nil {
		naPonte, parar := context.WithCancel(ctx)
		c.parar = parar
		falhou := false
		go ponte.Manter(naPonte, fora.Endereco, fora.chave, func(n net.Conn) { c.receber(ctx, n, regras) }, func(ligada bool, err error) {
			switch {
			case ligada:
				falhou = false
				c.log.Info("ponte ligada: o celular alcança o painel fora de casa")
			case !falhou && naPonte.Err() == nil:
				falhou = true
				c.log.Warn("ponte fora do ar, tentando de novo", "erro", err)
			}
		})
	}
}

func (c *Central) receber(ctx context.Context, n net.Conn, regras *tls.Config) {
	select {
	case c.vagas <- struct{}{}: // quem ainda não se identificou ocupa vaga
		go c.atender(ctx, tls.Server(n, regras))
	default:
		n.Close()
	}
}

func (c *Central) fechar() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.aberta != nil {
		c.aberta.Close()
		c.aberta = nil
	}
	if c.parar != nil {
		c.parar()
		c.parar = nil
	}
	for _, xs := range c.ligados {
		for x := range xs {
			go x.Close()
		}
	}
}

// linha lê até o fim da linha, com limite.
func lerLinha(r *bufio.Reader) (string, error) {
	var b []byte
	for len(b) < 600 {
		x, err := r.ReadByte()
		if err != nil {
			return "", err
		}
		if x == '\n' {
			return string(b), nil
		}
		b = append(b, x)
	}
	return "", errRecusado
}

// atender conversa com um aparelho. A primeira linha diz quem é e o que quer:
//
//	PAREAR prova nome resumo  liga um aparelho novo; o token nasce nele, e só o resumo vem
//	PAREAR prova nome   o mesmo, no aplicativo antigo: o token nasce aqui
//	TELA token          daqui em diante, HTTP
//	AVISOS token desde  fica aberta, um aviso por linha
//
// Quem não se identifica não chega nem na tela de entrar.
func (c *Central) atender(ctx context.Context, n *tls.Conn) {
	soltar := sync.OnceFunc(func() { <-c.vagas })
	defer soltar()
	passou := false
	defer func() {
		if !passou {
			n.Close()
		}
	}()
	n.SetDeadline(time.Now().Add(10 * time.Second)) //nolint:errcheck // o uso acusa
	if n.HandshakeContext(ctx) != nil {
		return
	}
	r := bufio.NewReader(n)
	l, err := lerLinha(r)
	if err != nil {
		return
	}
	p := strings.Fields(l)
	if len(p) < 2 {
		return
	}
	if p[0] == "PAREAR" && (len(p) == 3 || len(p) == 4) {
		c.parear(ctx, n, p[1:])
		return
	}
	id, err := c.quem(ctx, p[1])
	if err != nil {
		if errors.Is(err, errRecusado) {
			io.WriteString(n, "NAO\n") //nolint:errcheck // o celular volta para a tela de ligar
		}
		return
	}
	x := &conexao{Conn: n, r: r}
	switch p[0] {
	case "TELA":
		x.saiu = c.anotar(id, x, nil)
		passou = true
		if _, err := fmt.Fprintf(n, "OK %s\n", c.lugares()); err != nil {
			x.Close()
			return
		}
		n.SetDeadline(time.Time{}) //nolint:errcheck // agora quem cuida é o servidor HTTP
		soltar()
		select {
		case c.telas <- x:
		case <-c.parou:
			x.Close()
		}
	case "AVISOS":
		var desde int64
		if len(p) > 2 {
			fmt.Sscan(p[2], &desde) //nolint:errcheck // zero: nunca recebeu nada
		}
		fila := make(chan []byte, 16)
		x.saiu = c.anotar(id, x, fila)
		passou = true
		defer x.Close()
		if _, err := fmt.Fprintf(n, "OK %s\n", c.lugares()); err != nil {
			return
		}
		soltar()
		c.avisos(ctx, x, fila, desde)
	}
}

func (c *Central) avisos(ctx context.Context, x *conexao, fila chan []byte, desde int64) {
	escrever := func(l []byte) bool {
		x.SetWriteDeadline(time.Now().Add(20 * time.Second)) //nolint:errcheck // o Write acusa
		_, err := x.Write(append(l, '\n'))
		return err == nil
	}
	pulso := func() bool { l, _ := json.Marshal(recado{Em: time.Now().UnixMilli()}); return escrever(l) }
	var primeiro recado
	primeiro.Em = time.Now().UnixMilli()
	if desde > 0 {
		if a, tem := c.Pendente(ctx, desde); tem {
			primeiro.Aviso = a
		}
	}
	l, _ := json.Marshal(primeiro)
	if !escrever(l) {
		return
	}
	foi := make(chan struct{})
	go func() { // o celular não fala nada aqui: ler só serve para saber que ele saiu
		defer close(foi)
		x.SetReadDeadline(time.Time{}) //nolint:errcheck // idem
		io.Copy(io.Discard, x)         //nolint:errcheck // idem
	}()
	relogio := time.NewTicker(50 * time.Second)
	defer relogio.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-foi:
			return
		case <-relogio.C:
			if !pulso() {
				return
			}
		case l := <-fila:
			if !escrever(l) {
				return
			}
		}
	}
}

// lugares onde este painel atende agora. O celular guarda e se acha sozinho
// quando um deles muda.
func (c *Central) lugares() string {
	ips, nome := Enderecos()
	var lista []string
	for _, ip := range ips {
		lista = append(lista, ip.String())
	}
	if nome != "" {
		lista = append(lista, nome)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fora != nil {
		lista = append(lista, c.fora.noAviso())
	}
	if len(lista) == 0 {
		return "-"
	}
	return strings.Join(lista, ",")
}

func (c *Central) parear(ctx context.Context, n net.Conn, p []string) {
	recebida, e1 := b64.DecodeString(p[0])
	bruto, e2 := b64.DecodeString(p[1])
	if e1 != nil || e2 != nil {
		return
	}
	x := chegada{prova: recebida}
	token := ""
	if len(p) == 3 {
		var err error
		if x.hash, err = b64.DecodeString(p[2]); err != nil || len(x.hash) != 32 {
			return
		}
		x.extra = p[2]
	} else {
		bruta := make([]byte, 32)
		rand.Read(bruta)
		token = b64.EncodeToString(bruta)
		h := sha256.Sum256([]byte(token))
		x.hash = h[:]
	}
	x.nome = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == unicode.ReplacementChar {
			return -1
		}
		return r
	}, strings.TrimSpace(string(bruto)))
	if r := []rune(x.nome); len(r) > 60 {
		x.nome = string(r[:60])
	}
	if x.nome == "" {
		x.nome = "Celular"
	}
	c.mu.Lock()
	digital := c.digital
	c.mu.Unlock()
	codigo, novo, motivo, err := usar(ctx, c.b, digital, x)
	if err != nil {
		c.log.Error("ligar celular", "erro", err)
		io.WriteString(n, "NAO painel\n") //nolint:errcheck // o celular explica
		return
	}
	if motivo != "" {
		c.log.Warn("um celular tentou se ligar e não entrou", "codigo", motivo)
		fmt.Fprintf(n, "NAO %s\n", motivo) //nolint:errcheck // idem
		return
	}
	if token != "" {
		fmt.Fprintf(n, "OK %s %s\n", token, b64.EncodeToString(prova(codigo, "painel", digital, token))) //nolint:errcheck // idem
	} else { // se a resposta se perder, ele repete e recebe a mesma
		fmt.Fprintf(n, "OK %s %s\n", c.lugares(), b64.EncodeToString(prova(codigo, "painel", digital, x.extra))) //nolint:errcheck // idem
	}
	if novo {
		c.log.Info("celular ligado", "nome", x.nome)
		c.Ligou(x.nome)
	}
}

func (c *Central) quem(ctx context.Context, token string) (int64, error) {
	h := sha256.Sum256([]byte(token))
	var id int64
	err := c.b.Leitura.QueryRowContext(ctx, `SELECT id FROM celulares WHERE token_hash=?`, h[:]).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, errRecusado
	}
	if err == nil {
		agora := time.Now().UnixMilli()
		_, err = c.b.Escrita.ExecContext(ctx, `UPDATE celulares SET visto_em=? WHERE id=? AND coalesce(visto_em,0)<?`, agora, id, agora-30_000)
	}
	return id, err
}

func (c *Central) anotar(id int64, x net.Conn, fila chan []byte) func() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ligados[id] == nil {
		c.ligados[id] = map[net.Conn]chan []byte{}
	}
	c.ligados[id][x] = fila
	return func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if delete(c.ligados[id], x); len(c.ligados[id]) == 0 {
			delete(c.ligados, id)
		}
	}
}

// conexao de um celular já conhecido.
type conexao struct {
	net.Conn
	r    *bufio.Reader
	saiu func()
	uma  sync.Once
}

func (x *conexao) Read(b []byte) (int, error) { return x.r.Read(b) }
func (x *conexao) Close() error {
	x.uma.Do(x.saiu)
	return x.Conn.Close()
}

// DeCelular diz se a conexão veio por aqui.
func DeCelular(n net.Conn) bool { _, sim := n.(*conexao); return sim }

// Accept, Close e Addr entregam as telas ao servidor HTTP do painel.
func (c *Central) Accept() (net.Conn, error) {
	select {
	case x := <-c.telas:
		return x, nil
	case <-c.parou:
		return nil, net.ErrClosed
	}
}

// Close não faz nada: quem encerra é Trabalhar.
func (c *Central) Close() error { return nil }

// Addr da porta do celular.
func (c *Central) Addr() net.Addr { return &net.TCPAddr{} }
