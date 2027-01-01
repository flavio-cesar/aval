//go:build !windows

package main

import (
	"context"
	"os/exec"
)

func chamar(ctx context.Context, programa string, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, programa, args...)
}
