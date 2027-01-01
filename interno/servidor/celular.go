package servidor

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"time"

	aplicativo "github.com/flavio-cesar/aval/celular"
	"github.com/flavio-cesar/aval/interno/celular"
	"github.com/flavio-cesar/aval/interno/contas"
	"github.com/flavio-cesar/aval/interno/notificar"
	"github.com/flavio-cesar/aval/marca"
)

var errSemCelular = contas.Recusa("", "O aplicativo do celular liga no painel que roda no seu computador. Neste endereço, use o navegador.")

func (s *Servidor) celulares(ctx context.Context) ([]celular.Aparelho, error) {
	if s.celular == nil {
		return []celular.Aparelho{}, nil
	}
	return s.celular.Aparelhos(ctx)
}

func (s *Servidor) rotasDoCelular(d func(string, funcao)) {
	com := func(f funcao) funcao {
		return func(p *pedido) (any, error) {
			if s.celular == nil {
				return nil, errSemCelular
			}
			return f(p)
		}
	}
	d("POST /api/celulares/ligar", com(func(p *pedido) (any, error) {
		c, err := s.celular.Convidar(p.Context())
		if err != nil {
			return nil, err
		}
		lado, desenho, err := c.Desenho()
		return map[string]any{"convite": c, "lado": lado, "desenho": desenho}, err
	}))
	d("DELETE /api/celulares/{id}", com(func(p *pedido) (any, error) {
		return nil, s.celular.Desligar(p.Context(), p.id("id"))
	}))
	d("POST /api/celulares/{id}/testar", com(func(p *pedido) (any, error) {
		if !s.freio.tentar(limite{"teste-celular", 5, time.Minute}) {
			return nil, errMuitas
		}
		if id := p.id("id"); id == 0 || s.celular.Avisar(id, notificar.Teste()) == 0 {
			return nil, contas.Recusa("", "Este celular está fora de alcance agora. Abra o aplicativo nele e tente de novo.")
		}
		return nil, nil
	}))
}

// convidarPeloAgente deixa o agente mandar o QR Code na conversa. Só vale para
// agente deste computador: uma chave usada de fora não põe celular nenhum aqui.
func (s *Servidor) convidarPeloAgente(p *pedido) (any, error) {
	if s.celular == nil {
		return nil, errSemCelular
	}
	h, _, err := net.SplitHostPort(p.RemoteAddr)
	if ip := net.ParseIP(h); err != nil || !ip.IsLoopback() || peloCelular(p.Request) || p.Header.Get("X-Forwarded-For") != "" {
		return nil, contas.Recusa("", "Só um agente que roda no mesmo computador do painel pode ligar um celular.")
	}
	if !s.freio.tentar(limite{"convite-agente", 6, 10 * time.Minute}) {
		return nil, errMuitas
	}
	c, err := s.celular.Convidar(p.Context())
	if err != nil {
		return nil, err
	}
	imagem, err := c.PNG()
	return map[string]any{"convite": c, "png": imagem}, err
}

func baixarAPK(w http.ResponseWriter, r *http.Request) {
	b := aplicativo.APK()
	if len(b) == 0 {
		http.Error(w, "Esta versão saiu sem o aplicativo de Android.", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	w.Header().Set("Content-Disposition", `attachment; filename="`+marca.Atual.Nome+`.apk"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(b) //nolint:errcheck // o cliente pode ter ido embora
}
