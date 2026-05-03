package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"tcc-server/internal/debugadapter"
)

// esse amigo vai ser copiado pra dentro do container, e iniciar o runtime
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	log.SetFlags(log.Ltime)

	r := debugadapter.NewRuntime(os.Stdin, os.Stdout) // TODO adicionar o tal do stderr

	if err := r.Run(ctx); err != nil {
		log.Fatal(err)
	}
}
