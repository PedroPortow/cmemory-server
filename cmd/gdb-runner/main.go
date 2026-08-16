package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"tcc-server/internal/debugadapter"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	log.SetFlags(log.Ltime)

	r := debugadapter.NewRuntime(os.Stdin, os.Stdout)

	if err := r.Run(ctx); err != nil {
		log.Fatal(err)
	}
}
