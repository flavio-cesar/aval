package banco

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Cofre cifra o que não pode ficar aberto no banco: a chave das notificações
// e o que mais for segredo.
type Cofre struct{ aead cipher.AEAD }

// AbrirCofre usa a chave de PAINEL_CHAVE ou do arquivo chave.txt na pasta de
// dados, que é criado na primeira vez. Sem essa chave, uma cópia do banco não
// revela os segredos.
func AbrirCofre(pasta string) (*Cofre, error) {
	texto := os.Getenv("PAINEL_CHAVE")
	if texto == "" {
		arquivo := filepath.Join(pasta, "chave.txt")
		lido, err := os.ReadFile(arquivo)
		switch {
		case errors.Is(err, os.ErrNotExist):
			if _, erroBanco := os.Stat(filepath.Join(pasta, "decisoes.db")); erroBanco == nil {
				return nil, errors.New("achei o banco, mas não a chave.txt que abre os segredos dele: recupere o arquivo ou defina PAINEL_CHAVE")
			}
			nova := make([]byte, 32)
			rand.Read(nova)
			texto = base64.StdEncoding.EncodeToString(nova)
			if err := os.WriteFile(arquivo, []byte(texto+"\n"), 0o600); err != nil {
				return nil, fmt.Errorf("guardar a chave: %w", err)
			}
		case err != nil:
			return nil, fmt.Errorf("ler a chave: %w", err)
		default:
			texto = strings.TrimSpace(string(lido))
		}
	}
	chave, err := base64.StdEncoding.DecodeString(texto)
	if err != nil || len(chave) != 32 {
		return nil, errors.New("a chave do painel precisa ter 32 bytes em base64")
	}
	bloco, err := aes.NewCipher(chave)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(bloco)
	if err != nil {
		return nil, err
	}
	return &Cofre{aead}, nil
}

// Guardar cifra o valor. O lugar (tabela e campo) entra na conta, então um
// segredo copiado para outro campo não abre.
func (c *Cofre) Guardar(lugar string, valor []byte) []byte {
	return c.aead.Seal(nil, nil, valor, []byte(lugar))
}

// Abrir decifra. Valor vazio devolve vazio.
func (c *Cofre) Abrir(lugar string, cifrado []byte) ([]byte, error) {
	if len(cifrado) == 0 {
		return nil, nil
	}
	valor, err := c.aead.Open(nil, nil, cifrado, []byte(lugar))
	if err != nil {
		return nil, fmt.Errorf("não consegui abrir %s: a chave do painel mudou?", lugar)
	}
	return valor, nil
}
