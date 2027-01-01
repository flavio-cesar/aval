package agente

import "testing"

func TestCaminhoDeRedeNaoAbre(t *testing.T) {
	for _, nome := range []string{`\\servidor\x.png`, `//servidor/x.png`, `\/servidor/x.png`, `/\servidor\x.png`, `\\?\UNC\servidor\x.png`, `\??\UNC\servidor\x.png`, `/??/UNC/servidor/x.png`} {
		err := (&Cliente{}).comImagens(t.Context(), map[string]any{"imagens": []any{nome}})
		if err == nil || err.Error() != "Copie a imagem para este computador antes: caminho de rede não é lido." {
			t.Errorf("%s: %v", nome, err)
		}
	}
}
