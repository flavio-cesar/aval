// Package notificar decide quem precisa saber de quê e entrega.
package notificar

// Este arquivo cifra e assina mensagens Web Push com a biblioteca padrão:
// RFC 8291 (cifra), RFC 8188 (aes128gcm) e RFC 8292 (VAPID).

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var b64 = base64.RawURLEncoding

// maxMensagem é o limite de texto puro que todo serviço de push aceita.
const maxMensagem = 3000

func hk(segredo, sal []byte, info string, n int) ([]byte, error) {
	return hkdf.Key(sha256.New, segredo, sal, info, n)
}

// cifrar monta o corpo aes128gcm. A chave e o sal entram por parâmetro para o
// teste poder usar o exemplo da RFC.
func cifrar(mensagem, p256dh, auth []byte, minha *ecdh.PrivateKey, sal []byte) ([]byte, error) {
	if len(mensagem) > maxMensagem {
		return nil, errors.New("mensagem grande demais")
	}
	dele, err := ecdh.P256().NewPublicKey(p256dh)
	if err != nil {
		return nil, fmt.Errorf("chave do aparelho: %w", err)
	}
	comum, err := minha.ECDH(dele)
	if err != nil {
		return nil, err
	}
	publica := minha.PublicKey().Bytes()
	ikm, err := hk(comum, auth, "WebPush: info\x00"+string(p256dh)+string(publica), 32)
	if err != nil {
		return nil, err
	}
	chave, err := hk(ikm, sal, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hk(ikm, sal, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	bloco, err := aes.NewCipher(chave)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(bloco)
	if err != nil {
		return nil, err
	}
	var saida bytes.Buffer
	saida.Write(sal)
	binary.Write(&saida, binary.BigEndian, uint32(4096)) //nolint:errcheck // Buffer não falha
	saida.WriteByte(byte(len(publica)))
	saida.Write(publica)
	saida.Write(gcm.Seal(nil, nonce, append(bytes.Clone(mensagem), 2), nil))
	return saida.Bytes(), nil
}

// Vapid identifica este painel para os serviços de push.
type Vapid struct {
	privada *ecdsa.PrivateKey
	publica string
}

// NovaVapid cria o par de chaves e devolve também a forma de guardar.
func NovaVapid() (*Vapid, []byte, error) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	der, err := x509.MarshalECPrivateKey(k)
	if err != nil {
		return nil, nil, err
	}
	v, err := LerVapid(der)
	return v, der, err
}

// LerVapid abre as chaves guardadas.
func LerVapid(der []byte) (*Vapid, error) {
	k, err := x509.ParseECPrivateKey(der)
	if err != nil {
		return nil, err
	}
	pub, err := k.PublicKey.ECDH()
	if err != nil {
		return nil, err
	}
	return &Vapid{privada: k, publica: b64.EncodeToString(pub.Bytes())}, nil
}

// Publica vai para o navegador na hora de inscrever o aparelho.
func (v *Vapid) Publica() string { return v.publica }

func (v *Vapid) autorizacao(endereco, contato string, agora time.Time) (string, error) {
	u, err := url.Parse(endereco)
	if err != nil {
		return "", err
	}
	corpo, err := json.Marshal(map[string]any{"aud": u.Scheme + "://" + u.Host, "exp": agora.Add(12 * time.Hour).Unix(), "sub": contato})
	if err != nil {
		return "", err
	}
	texto := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + b64.EncodeToString(corpo)
	h := sha256.Sum256([]byte(texto))
	r, s, err := ecdsa.Sign(rand.Reader, v.privada, h[:])
	if err != nil {
		return "", err
	}
	assinatura := make([]byte, 64)
	r.FillBytes(assinatura[:32])
	s.FillBytes(assinatura[32:])
	return "vapid t=" + texto + "." + b64.EncodeToString(assinatura) + ", k=" + v.publica, nil
}

// Destino é um aparelho inscrito.
type Destino struct {
	Endereco     string
	P256dh, Auth []byte
}

// ErrSumiu diz que o aparelho desinstalou o app ou desligou as notificações.
var ErrSumiu = errors.New("o aparelho não recebe mais notificações")

type erroPush struct {
	codigo int
	texto  string
	depois time.Duration
}

func (e *erroPush) Error() string { return fmt.Sprintf("serviço de push: %d %s", e.codigo, e.texto) }

// definitivo diz que repetir não adianta.
func (e *erroPush) definitivo() bool {
	return e.codigo >= 400 && e.codigo < 500 && e.codigo != 408 && e.codigo != 429
}

// Enviador entrega uma mensagem a um aparelho.
type Enviador interface {
	Enviar(ctx context.Context, d Destino, mensagem []byte, assunto string) error
}

// WebPush entrega pelo serviço do navegador: Google, Apple, Mozilla ou Microsoft.
type WebPush struct {
	Vapid   *Vapid
	Contato string // mailto: ou https:, exigido pela Apple
	HTTP    *http.Client
}

// Enviar cifra e manda.
func (w *WebPush) Enviar(ctx context.Context, d Destino, mensagem []byte, assunto string) error {
	minha, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	sal := make([]byte, 16)
	rand.Read(sal)
	corpo, err := cifrar(mensagem, d.P256dh, d.Auth, minha, sal)
	if err != nil {
		return err
	}
	aut, err := w.Vapid.autorizacao(d.Endereco, w.Contato, time.Now())
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.Endereco, bytes.NewReader(corpo))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", aut)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", "86400")
	req.Header.Set("Urgency", "high")
	if assunto != "" {
		req.Header.Set("Topic", assunto)
	}
	resp, err := w.HTTP.Do(req)
	if err != nil {
		// O erro do Go traz o endereço do aparelho, que é secreto.
		var u *url.Error
		if errors.As(err, &u) {
			err = u.Err
		}
		return err
	}
	defer resp.Body.Close()
	texto, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return nil
	case resp.StatusCode == 404 || resp.StatusCode == 410:
		return ErrSumiu
	}
	e := &erroPush{codigo: resp.StatusCode, texto: strings.TrimSpace(string(texto))}
	if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
		e.depois = time.Duration(s) * time.Second
	}
	return e
}
