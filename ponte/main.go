// A ponte: um programa pequeno para um servidor seu, que leva o celular até o
// painel fora de casa. É opcional. Veja docs/CELULAR.md.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/flavio-cesar/aval/interno/ponte"
)

func main() {
	if err := rodar(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func rodar() error {
	escuta := flag.String("escuta", ":8443", "porta da ponte")
	lista := flag.String("paineis", "paineis.txt", "arquivo com a chave pública de cada painel, uma por linha; o painel mostra a dele em: painel ponte")
	flag.Parse()
	corpo, err := os.ReadFile(*lista)
	if err != nil {
		return err
	}
	var chaves []string
	for l := range strings.Lines(string(corpo)) {
		if c := strings.Fields(l); len(c) > 0 && !strings.HasPrefix(c[0], "#") {
			chaves = append(chaves, c[0])
		}
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	s, err := ponte.Nova(log, chaves)
	if err != nil {
		return err
	}
	l, err := net.Listen("tcp", *escuta)
	if err != nil {
		return err
	}
	ctx, parar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer parar()
	log.Info("ponte ligada", "escuta", l.Addr().String(), "paineis", len(chaves))
	if err := s.Atender(ctx, l); err != nil && !errors.Is(err, net.ErrClosed) {
		return err
	}
	return nil
}
