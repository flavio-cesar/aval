// Package marca guarda o nome e as cores do painel. Para trocar o nome, mude
// marca.json: o servidor e a tela leem daqui.
package marca

import (
	_ "embed"
	"encoding/json"
)

//go:embed marca.json
var texto []byte

// Marca do painel.
type Marca struct {
	Nome     string `json:"nome"`
	Frase    string `json:"frase"`
	Fundo    string `json:"fundo"`
	Tinta    string `json:"tinta"`
	Destaque string `json:"destaque"`
}

// Atual é a marca lida do arquivo.
var Atual = func() Marca {
	var m Marca
	if err := json.Unmarshal(texto, &m); err != nil {
		panic("marca.json: " + err.Error())
	}
	return m
}()
