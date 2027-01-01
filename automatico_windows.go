package main

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"syscall"

	"golang.org/x/sys/windows/registry"

	"github.com/flavio-cesar/aval/marca"
)

// Fica na lista que o Windows mostra em Configurações, Aplicativos, Inicialização.
const chaveDoInicio = `Software\Microsoft\Windows\CurrentVersion\Run`

func linhaDoInicio(args []string) string {
	l := make([]string, len(args))
	for i, a := range args {
		l[i] = syscall.EscapeArg(a)
	}
	return strings.Join(l, " ")
}

func porNoInicio(args []string) error {
	linha := linhaDoInicio(args)
	if len(linha) > 260 { // o Windows ignora linhas maiores, sem avisar
		return errors.New("o caminho do programa é comprido demais para o Windows ligar sozinho. Mova para uma pasta mais curta")
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, chaveDoInicio, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue(marca.Atual.Nome, linha)
}

func tirarDoInicio() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, chaveDoInicio, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.DeleteValue(marca.Atual.Nome); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

// semJanela liga o painel de novo, sem janela, e termina este.
func semJanela(o opcoes) error {
	eu, err := os.Executable()
	if err != nil {
		return err
	}
	l, err := abrirRegistro(o.dados)
	if err != nil {
		return err
	}
	defer l.Close()
	args := append([]string{"-sem-navegador"}, argumentosDoInicio(o)...)
	c := exec.Command(eu, args...)
	c.Stdout, c.Stderr = l, l
	const semConsole = 0x08000000 // CREATE_NO_WINDOW
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: semConsole | syscall.CREATE_NEW_PROCESS_GROUP}
	return c.Start()
}
