// Package celular liga o aplicativo do celular direto a este computador, sem
// servidor no meio. O celular prova que tem o código, e o painel prova que é o
// painel; depois disso, cada aparelho usa um token próprio, que dá para cortar.
package celular

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"strings"
	"time"

	"rsc.io/qr"

	"github.com/flavio-cesar/aval/interno/banco"
	"github.com/flavio-cesar/aval/interno/contas"
)

const (
	validade   = 10 * time.Minute
	maxErros   = 10
	lugarCod   = "celular.codigo"
	lugarIdent = "celular.identidade"
	// prefixo diz ao aplicativo o que é este texto e em que formato veio.
	prefixo = "PAINEL1"
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// Convite é o que liga um celular: o mesmo conteúdo em imagem, em texto para
// colar e na forma curta para digitar.
type Convite struct {
	Texto    string `json:"texto"`
	Endereco string `json:"endereco"`
	Codigo   string `json:"codigo"`
	Ate      int64  `json:"ate"`
	// PelaPonte diz que o código serve fora de casa também.
	PelaPonte bool `json:"pelaPonte"`
}

// Convidar cria um código novo. Vale por 10 minutos e liga um aparelho só.
// Funciona com o painel ligado em outro processo: ele vê o código no banco.
func Convidar(ctx context.Context, b *banco.Banco, porta string) (Convite, error) {
	var temDono bool
	if err := b.Leitura.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM usuarios)`).Scan(&temDono); err != nil {
		return Convite{}, err
	}
	if !temDono {
		return Convite{}, contas.Recusa("", "Crie seu acesso no painel antes de ligar um celular.")
	}
	cert, err := identidade(ctx, b)
	if err != nil {
		return Convite{}, err
	}
	codigo := sortear()
	ate := time.Now().Add(validade).UnixMilli()
	if _, err := b.Escrita.ExecContext(ctx, `INSERT INTO celular_codigo (id, cifrado, ate) VALUES (1,?,?)
		ON CONFLICT(id) DO UPDATE SET cifrado=excluded.cifrado, ate=excluded.ate, erros=0, usado_por=NULL`, b.Cofre.Guardar(lugarCod, []byte(codigo)), ate); err != nil {
		return Convite{}, err
	}
	lugares, nome := Enderecos()
	fora, err := pontoDeFora(b.Pasta, cert)
	if err != nil {
		return Convite{}, err
	}
	c := Convite{Texto: montar(codigo, resumo(cert.Certificate[0]), porta, lugares, nome, fora), PelaPonte: fora != nil, Codigo: codigo[:5] + "-" + codigo[5:], Ate: ate}
	if len(lugares) > 0 {
		c.Endereco = net.JoinHostPort(lugares[0].String(), porta)
	}
	return c, nil
}

func sortear() string {
	const letras = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
	b := make([]byte, 0, 10)
	for len(b) < 10 {
		var x [1]byte
		rand.Read(x[:])
		if int(x[0]) < 256/len(letras)*len(letras) { // sem preferência por letra nenhuma
			b = append(b, letras[int(x[0])%len(letras)])
		}
	}
	return string(b)
}

// montar põe tudo num texto só com letras maiúsculas e números: cabe num QR Code
// pequeno e sobrevive a colar em qualquer conversa.
func montar(codigo string, digital [32]byte, porta string, lugares []net.IP, nome string, fora *Ponto) string {
	var p uint16
	fmt.Sscan(porta, &p) //nolint:errcheck // a porta já abriu antes
	var b bytes.Buffer
	b.WriteString(codigo)
	b.Write(digital[:])
	binary.Write(&b, binary.BigEndian, p) //nolint:errcheck // Buffer não falha
	b.WriteByte(byte(len(lugares)))
	for _, ip := range lugares {
		b.Write(ip.To4())
	}
	b.WriteByte(byte(len(nome)))
	b.WriteString(nome)
	if fora != nil { // no fim: aplicativo antigo não lê esta parte e segue funcionando
		b.WriteByte(byte(len(fora.Endereco)))
		b.WriteString(fora.Endereco)
		b.Write(fora.Sala[:])
	}
	conta := sha256.Sum256(b.Bytes())
	b.Write(conta[:3]) // pega cópia cortada ou trocada
	return prefixo + b32.EncodeToString(b.Bytes())
}

// Desenho do QR Code: o lado, em quadradinhos, e o caminho em SVG.
func (c Convite) Desenho() (lado int, caminho string, err error) {
	q, err := qr.Encode(c.Texto, qr.M)
	if err != nil {
		return 0, "", err
	}
	var s strings.Builder
	for y := range q.Size {
		for x := 0; x < q.Size; x++ {
			n := 0
			for q.Black(x+n, y) {
				n++
			}
			if n > 0 {
				fmt.Fprintf(&s, "M%d %dh%dv1h-%dz", x, y, n, n)
				x += n
			}
		}
	}
	return q.Size, s.String(), nil
}

// PNG do QR Code, para mandar numa conversa.
func (c Convite) PNG() ([]byte, error) {
	q, err := qr.Encode(c.Texto, qr.M)
	if err != nil {
		return nil, err
	}
	q.Scale = 10
	return q.PNG(), nil
}

// NoTerminal desenha o QR Code com blocos, duas linhas por linha de texto.
func (c Convite) NoTerminal() (string, error) {
	q, err := qr.Encode(c.Texto, qr.M)
	if err != nil {
		return "", err
	}
	var s strings.Builder
	for y := -2; y < q.Size+2; y += 2 {
		s.WriteString("  ")
		for x := -2; x < q.Size+2; x++ {
			// Fundo claro desenhado: funciona em terminal escuro.
			switch cima, baixo := !q.Black(x, y), !q.Black(x, y+1); {
			case cima && baixo:
				s.WriteString("█")
			case cima:
				s.WriteString("▀")
			case baixo:
				s.WriteString("▄")
			default:
				s.WriteString(" ")
			}
		}
		s.WriteString("\n")
	}
	return s.String(), nil
}

func resumo(der []byte) [32]byte { return sha256.Sum256(der) }

// prova mostra que quem fala tem o código sem dizer qual é. A digital do
// certificado entra na conta: quem se puser no meio usa outro certificado, e a
// prova que ele receber não serve no painel de verdade.
func prova(codigo, quem string, digital [32]byte, extra string) []byte {
	m := hmac.New(sha256.New, []byte(codigo))
	m.Write([]byte(quem))
	m.Write(digital[:])
	m.Write([]byte(extra))
	return m.Sum(nil)
}

// Motivos de um código não servir. Vão até o celular, que explica à pessoa.
const (
	foiErrado  = "errado"
	foiVencido = "vencido"
	foiUsado   = "usado"
	foiMuitos  = "muitos"
)

type chegada struct {
	prova []byte
	extra string // o que entrou na prova além do código
	hash  []byte // resumo do token deste celular
	nome  string
}

// usar confere a prova e guarda o celular, tudo ou nada: tentativa que falha não
// gasta o código. O mesmo celular pode repetir, porque a resposta às vezes se
// perde no caminho.
func usar(ctx context.Context, b *banco.Banco, digital [32]byte, x chegada) (codigo string, novo bool, motivo string, err error) {
	err = b.Transacao(ctx, func(tx *sql.Tx) error {
		var cifrado, usadoPor []byte
		var ate int64
		var erros int
		err := tx.QueryRowContext(ctx, `SELECT cifrado, ate, erros, usado_por FROM celular_codigo WHERE id=1`).Scan(&cifrado, &ate, &erros, &usadoPor)
		if errors.Is(err, sql.ErrNoRows) {
			motivo = foiErrado
			return nil
		}
		if err != nil {
			return err
		}
		aberto, err := b.Cofre.Abrir(lugarCod, cifrado)
		if err != nil {
			return err
		}
		codigo = string(aberto)
		if erros >= maxErros {
			motivo = foiMuitos
			return nil
		}
		if !hmac.Equal(x.prova, prova(codigo, "celular", digital, x.extra)) {
			motivo = foiErrado
			_, err = tx.ExecContext(ctx, `UPDATE celular_codigo SET erros=erros+1`)
			return err
		}
		agora := time.Now().UnixMilli()
		if usadoPor != nil {
			if !bytes.Equal(usadoPor, x.hash) {
				motivo = foiUsado
			}
			return nil
		}
		if agora >= ate {
			motivo = foiVencido
			return nil
		}
		novo = true
		if _, err := tx.ExecContext(ctx, `INSERT INTO celulares (nome, token_hash, criado_em) VALUES (?,?,?)`, x.nome, x.hash, agora); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE celular_codigo SET usado_por=?`, x.hash)
		return err
	})
	return codigo, novo, motivo, err
}

// identidade devolve o certificado deste painel, criado na primeira vez. Ninguém
// precisa confiar nele de antemão: o celular guarda a digital que veio no convite.
func identidade(ctx context.Context, b *banco.Banco) (tls.Certificate, error) {
	var saida tls.Certificate
	err := b.Transacao(ctx, func(tx *sql.Tx) error {
		var cifrado []byte
		err := tx.QueryRowContext(ctx, `SELECT cifrado FROM celular_identidade WHERE id=1`).Scan(&cifrado)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		var chaveDER []byte
		if err == nil {
			if chaveDER, err = b.Cofre.Abrir(lugarIdent, cifrado); err != nil {
				return err
			}
			if len(chaveDER) < 2 {
				return errors.New("a identidade guardada está incompleta")
			}
			n := int(binary.BigEndian.Uint16(chaveDER))
			if len(chaveDER) < 2+n {
				return errors.New("a identidade guardada está incompleta")
			}
			chave, err := x509.ParseECPrivateKey(chaveDER[2+n:])
			if err != nil {
				return err
			}
			saida = tls.Certificate{Certificate: [][]byte{chaveDER[2 : 2+n]}, PrivateKey: chave}
			return nil
		}
		chave, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return err
		}
		serie, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
		if err != nil {
			return err
		}
		m := &x509.Certificate{SerialNumber: serie, Subject: pkix.Name{CommonName: "painel"}, NotBefore: time.Now().Add(-24 * time.Hour), NotAfter: time.Now().AddDate(30, 0, 0),
			KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
		der, err := x509.CreateCertificate(rand.Reader, m, m, &chave.PublicKey, chave)
		if err != nil {
			return err
		}
		if chaveDER, err = x509.MarshalECPrivateKey(chave); err != nil {
			return err
		}
		junto := append(binary.BigEndian.AppendUint16(nil, uint16(len(der))), der...)
		junto = append(junto, chaveDER...)
		saida = tls.Certificate{Certificate: [][]byte{der}, PrivateKey: chave}
		_, err = tx.ExecContext(ctx, `INSERT INTO celular_identidade (id, cifrado) VALUES (1,?)`, b.Cofre.Guardar(lugarIdent, junto))
		return err
	})
	return saida, err
}

var redeDoTunel = net.IPNet{IP: net.IPv4(100, 64, 0, 0).To4(), Mask: net.CIDRMask(10, 32)}

// Enderecos deste computador que um celular pode alcançar: a rede da casa
// primeiro, a rede privada (Tailscale e parecidas) depois. E o nome do
// computador, que continua valendo quando o roteador troca o número.
func Enderecos() ([]net.IP, string) {
	if v := os.Getenv("PAINEL_CELULAR_ENDERECO"); v != "" {
		return []net.IP{net.ParseIP(v).To4()}, ""
	}
	var casa, tunel []net.IP
	placas, _ := net.Interfaces()
	for _, p := range placas {
		if p.Flags&net.FlagUp == 0 || p.Flags&net.FlagLoopback != 0 || virtual(p.Name) {
			continue
		}
		as, _ := p.Addrs()
		for _, a := range as {
			r, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := r.IP.To4()
			switch {
			case ip == nil:
			case redeDoTunel.Contains(ip):
				tunel = append(tunel, ip)
			case ip.IsPrivate():
				casa = append(casa, ip)
			}
		}
	}
	nome, _ := os.Hostname()
	nome = strings.ToLower(nome)
	if nome == "" || len(nome) > 40 || strings.ContainsFunc(nome, func(r rune) bool { return r != '-' && (r < '0' || r > '9') && (r < 'a' || r > 'z') }) {
		nome = ""
	} else {
		nome += ".local"
	}
	return append(casa[:min(len(casa), 4)], tunel[:min(len(tunel), 2)]...), nome
}

func virtual(nome string) bool {
	nome = strings.ToLower(nome)
	for _, x := range []string{"virtual", "vmware", "vethernet", "wsl", "docker", "hyper-v", "npcap", "bluetooth", "warp", "vbox", "veth", "br-"} {
		if strings.Contains(nome, x) {
			return true
		}
	}
	return false
}
