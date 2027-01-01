package servidor

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"

	"github.com/flavio-cesar/aval/marca"
)

type arquivo struct {
	corpo, zip []byte
	tipo, etag string
	fixo       bool
}

type tela struct{ arquivos map[string]*arquivo }

// novaTela carrega e comprime os arquivos uma vez só, na partida.
func novaTela(f fs.FS) (*tela, error) {
	t := &tela{arquivos: map[string]*arquivo{}}
	if f != nil {
		err := fs.WalkDir(f, ".", func(nome string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || strings.HasPrefix(path.Base(nome), ".") {
				return err
			}
			b, err := fs.ReadFile(f, nome)
			if err != nil {
				return err
			}
			t.por("/"+nome, b, strings.HasPrefix(nome, "assets/"))
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	m := marca.Atual
	manifesto, _ := json.Marshal(map[string]any{
		"id": "/", "name": m.Nome, "short_name": m.Nome, "description": m.Frase, "lang": "pt-BR", "dir": "ltr",
		"start_url": "/?de=app", "scope": "/", "display": "standalone", "orientation": "any",
		"background_color": m.Fundo, "theme_color": m.Fundo, "categories": []string{"productivity", "developer"},
		"icons": []map[string]string{
			{"src": "/icones/192.png", "sizes": "192x192", "type": "image/png"},
			{"src": "/icones/512.png", "sizes": "512x512", "type": "image/png"},
			{"src": "/icones/recortavel-512.png", "sizes": "512x512", "type": "image/png", "purpose": "maskable"},
		},
	})
	t.por("/manifest.webmanifest", manifesto, false)
	return t, nil
}

func (t *tela) por(nome string, b []byte, fixo bool) {
	h := sha256.Sum256(b)
	tipo := mime.TypeByExtension(path.Ext(nome))
	switch path.Ext(nome) { // o Windows às vezes registra tipos errados
	case ".js":
		tipo = "text/javascript; charset=utf-8"
	case ".css":
		tipo = "text/css; charset=utf-8"
	case ".html":
		tipo = "text/html; charset=utf-8"
	case ".webmanifest":
		tipo = "application/manifest+json"
	case ".woff2":
		tipo = "font/woff2"
	case ".svg":
		tipo = "image/svg+xml"
	}
	a := &arquivo{corpo: b, tipo: tipo, etag: `"` + hex.EncodeToString(h[:8]) + `"`, fixo: fixo}
	if strings.HasPrefix(tipo, "text/") || strings.Contains(tipo, "json") || strings.Contains(tipo, "svg") {
		var z bytes.Buffer
		g, _ := gzip.NewWriterLevel(&z, gzip.BestCompression)
		g.Write(b) //nolint:errcheck // Buffer não falha
		g.Close()  //nolint:errcheck // idem
		if z.Len() < len(b) {
			a.zip = z.Bytes()
		}
	}
	t.arquivos[nome] = a
}

func (t *tela) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "método não permitido", http.StatusMethodNotAllowed)
		return
	}
	a := t.arquivos[r.URL.Path]
	if a == nil {
		if path.Ext(r.URL.Path) != "" {
			http.NotFound(w, r)
			return
		}
		// Toda rota sem extensão é uma tela do app.
		if a = t.arquivos["/index.html"]; a == nil {
			http.Error(w, "A tela não foi incluída nesta versão. Rode: npm run build, dentro de web.", http.StatusNotFound)
			return
		}
	}
	c := w.Header()
	c.Set("Content-Type", a.tipo)
	c.Set("ETag", a.etag)
	c.Set("Vary", "Accept-Encoding")
	if a.fixo {
		c.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		c.Set("Cache-Control", "no-cache")
	}
	if r.Header.Get("If-None-Match") == a.etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	corpo := a.corpo
	if a.zip != nil && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		c.Set("Content-Encoding", "gzip")
		corpo = a.zip
	}
	if r.Method == http.MethodHead {
		return
	}
	w.Write(corpo) //nolint:errcheck // o cliente pode ter ido embora
}
