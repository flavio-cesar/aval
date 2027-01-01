// Empacotar junta cada programa de dist/solto com as licenças e escreve a soma
// de conferência. Data, dono e ordem são fixos: quem montar a mesma versão chega
// aos mesmos arquivos, byte por byte.
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var junto = []string{"LICENSE", "docs/licencas/TERCEIROS.txt", "celular/android/libs/LICENCA-zxing.txt"}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "uso: go run ./ferramentas/empacotar dist")
		os.Exit(2)
	}
	if err := empacotar(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type arquivo struct {
	nome     string
	corpo    []byte
	programa bool
}

func empacotar(dist string) error {
	pastas, err := os.ReadDir(filepath.Join(dist, "solto"))
	if err != nil {
		return err
	}
	var somas strings.Builder
	for _, p := range pastas {
		nome := p.Name()
		programa := "painel"
		if strings.Contains(nome, "windows") {
			programa = "painel.exe"
		}
		b, err := os.ReadFile(filepath.Join(dist, "solto", nome, programa))
		if err != nil {
			return err
		}
		as := []arquivo{{nome + "/" + programa, b, true}}
		for _, j := range junto {
			if b, err = os.ReadFile(j); err != nil {
				return err
			}
			as = append(as, arquivo{nome + "/" + filepath.Base(j), b, false})
		}
		var saida []byte
		final := nome + ".tar.gz"
		if programa == "painel.exe" {
			final = nome + ".zip"
			saida, err = comoZip(as)
		} else {
			saida, err = comoTar(as)
		}
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dist, final), saida, 0o644); err != nil {
			return err
		}
		linha := fmt.Sprintf("%x  %s\n", sha256.Sum256(saida), final)
		fmt.Print("  " + linha)
		somas.WriteString(linha)
	}
	return os.WriteFile(filepath.Join(dist, "SOMAS.txt"), []byte(somas.String()), 0o644)
}

var data = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)

func comoZip(as []arquivo) ([]byte, error) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, a := range as {
		w, err := z.CreateHeader(&zip.FileHeader{Name: a.nome, Method: zip.Deflate, Modified: data})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(a.corpo); err != nil {
			return nil, err
		}
	}
	err := z.Close()
	return b.Bytes(), err
}

func comoTar(as []arquivo) ([]byte, error) {
	var b bytes.Buffer
	g := gzip.NewWriter(&b)
	t := tar.NewWriter(g)
	for _, a := range as {
		modo := int64(0o644)
		if a.programa {
			modo = 0o755
		}
		if err := t.WriteHeader(&tar.Header{Name: a.nome, Mode: modo, Size: int64(len(a.corpo)), ModTime: data}); err != nil {
			return nil, err
		}
		if _, err := t.Write(a.corpo); err != nil {
			return nil, err
		}
	}
	if err := t.Close(); err != nil {
		return nil, err
	}
	err := g.Close()
	return b.Bytes(), err
}
