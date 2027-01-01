// Package aplicativo leva o APK pronto dentro do programa. A fonte está em
// celular/android, e bash celular/montar.sh refaz o arquivo.
package aplicativo

import "embed"

//go:embed all:apk
var pasta embed.FS

// APK devolve o aplicativo de Android, ou nada se esta versão saiu sem ele.
func APK() []byte {
	b, _ := pasta.ReadFile("apk/painel.apk")
	return b
}
