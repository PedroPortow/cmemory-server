package gdbrunner

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"tcc-server/internal/runner"
)

// esse amigo vai ser copiado pra dentro do container, e iniciar o runner
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	log.SetFlags(log.Ltime)

	r := runner.New(os.Stdin, os.Stdout) // TODO adicionar o tal do stderr

	if err := r.Run(ctx); err != nil {
		log.Fatal(err)
	}
}
