package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	debugworker "tcc-server/internal/debug/worker"
)

func main() {
	binaryPath := flag.String("binary", "", "path to the program binary")
	flag.Parse()
	if *binaryPath == "" {
		log.Fatal("--binary is required")
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	log.SetFlags(log.Ltime)

	r := debugworker.NewRuntime(os.Stdin, os.Stdout)

	if err := r.Run(ctx, *binaryPath); err != nil {
		log.Fatal(err)
	}
}
