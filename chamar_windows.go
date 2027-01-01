package main

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// chamar roda outro programa. O Claude Code e o Codex instalados pelo npm são
// arquivos .cmd, e o cmd do Windows se perde quando o caminho deles e um dos
// argumentos têm espaço: aí a linha inteira precisa de aspas próprias.
func chamar(ctx context.Context, programa string, args ...string) *exec.Cmd {
	if e := strings.ToLower(filepath.Ext(programa)); e != ".cmd" && e != ".bat" {
		return exec.CommandContext(ctx, programa, args...)
	}
	c := exec.CommandContext(ctx, "cmd.exe")
	linha := `"` + programa + `"`
	for _, a := range args {
		// Fora das aspas, um & no caminho viraria outro comando. O % é lido até
		// dentro delas.
		if strings.ContainsAny(a, "%\"\r\n") {
			c.Err = errors.New("o caminho tem um caractere que o cmd do Windows não aceita (% ou aspas). Mova o programa para outra pasta")
			return c
		}
		linha += ` "` + a + `"`
	}
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /d /s /c "` + linha + `"`}
	return c
}
