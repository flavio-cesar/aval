package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// O claude do npm é um .cmd. Espaço e & no caminho não podem partir a linha.
func TestChamarCmdComCaminhoDificil(t *testing.T) {
	pasta := filepath.Join(t.TempDir(), "A&B com espaço")
	if err := os.MkdirAll(pasta, 0o700); err != nil {
		t.Fatal(err)
	}
	falso := filepath.Join(pasta, "claude.cmd")
	if err := os.WriteFile(falso, []byte("@echo off\r\n:volta\r\nif \"%~1\"==\"\" exit /b\r\necho [%1]\r\nshift\r\ngoto volta\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := chamar(t.Context(), falso, "mcp", "add", "--", `Q:\A&B\painel.exe`, `C:\x y\painel.exe`, "-agente").CombinedOutput()
	junto := strings.Join(strings.Fields(strings.ReplaceAll(string(s), `x y`, `x_y`)), " ")
	if quer := `["mcp"] ["add"] ["--"] ["Q:\A&B\painel.exe"] ["C:\x_y\painel.exe"] ["-agente"]`; err != nil || junto != quer {
		t.Fatalf("%v\nveio  %s\nquero %s", err, junto, quer)
	}
	if err := chamar(t.Context(), falso, `C:\%PATH%\painel.exe`).Run(); err == nil || !strings.Contains(err.Error(), "%") {
		t.Fatalf("devia recusar o %%: %v", err)
	}
}
