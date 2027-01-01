package notificar

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func de64(s string) []byte {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

// Exemplo do apêndice A da RFC 8291.
const (
	uaPublica = "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"
	uaAuth    = "BTBZMqHH6r4Tts7J_aSIgg"
)

func TestCifraIgualAoExemploDaRFC(t *testing.T) {
	minha, err := ecdh.P256().NewPrivateKey(de64("yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := cifrar(de64("V2hlbiBJIGdyb3cgdXAsIEkgd2FudCB0byBiZSBhIHdhdGVybWVsb24"), de64(uaPublica), de64(uaAuth), minha, de64("DGv6ra1nlYgDCS1FRnbzlw"))
	if err != nil {
		t.Fatal(err)
	}
	esperado := "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A8"
	if got := b64.EncodeToString(b[:86]); got != esperado {
		t.Fatalf("cabeçalho\n%s\n%s", got, esperado)
	}
	if got := b64.EncodeToString(b[86:]); got != "8pfeW0KbunFT06SuDKoJH9Ql87S1QUrdirN6GcG7sFz1y1sqLgVi1VhjVkHsUoEsbI_0LpXMuGvnzQ" {
		t.Fatalf("texto cifrado %s", got)
	}
}

func TestEnvioAssinado(t *testing.T) {
	v, der, err := NovaVapid()
	if err != nil {
		t.Fatal(err)
	}
	if o, err := LerVapid(der); err != nil || o.Publica() != v.Publica() {
		t.Fatal("a chave guardada não volta igual", err)
	}
	codigo := 201
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a := r.Header.Get("Authorization")
		tk, k, ok := strings.Cut(strings.TrimPrefix(a, "vapid t="), ", k=")
		p := strings.Split(tk, ".")
		if !ok || len(p) != 3 || k != v.Publica() {
			t.Errorf("autorização %q", a)
			return
		}
		var c struct {
			Aud, Sub string
			Exp      int64
		}
		json.Unmarshal(de64(p[1]), &c) //nolint:errcheck // conferido abaixo
		h := sha256.Sum256([]byte(p[0] + "." + p[1]))
		sig := de64(p[2])
		if c.Aud != "http://"+r.Host || c.Sub != "mailto:a@b.co" || !ecdsa.Verify(&v.privada.PublicKey, h[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
			t.Errorf("assinatura não confere: %+v", c)
		}
		if r.Header.Get("TTL") == "" || r.Header.Get("Content-Encoding") != "aes128gcm" {
			t.Errorf("cabeçalhos %v", r.Header)
		}
		w.WriteHeader(codigo)
	}))
	defer s.Close()
	w := &WebPush{Vapid: v, Contato: "mailto:a@b.co", HTTP: s.Client()}
	d := Destino{s.URL + "/x", de64(uaPublica), de64(uaAuth)}
	if err := w.Enviar(context.Background(), d, []byte("oi"), ""); err != nil {
		t.Fatal(err)
	}
	codigo = 410
	if err := w.Enviar(context.Background(), d, []byte("oi"), ""); !errors.Is(err, ErrSumiu) {
		t.Fatal(err)
	}
	codigo = 403
	var ep *erroPush
	if err := w.Enviar(context.Background(), d, []byte("oi"), ""); !errors.As(err, &ep) || !ep.definitivo() {
		t.Fatal(err)
	}
}
