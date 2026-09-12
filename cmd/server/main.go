package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"tcc-server/internal/api"
	"tcc-server/internal/execution"
	"tcc-server/internal/sandbox"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	log.SetFlags(log.Ltime)

	handlerConfig := api.DefaultConfig()

	sandboxManager, err := sandbox.NewManager(sandbox.DefaultConfig())
	if err != nil {
		log.Fatalf("create sandbox manager: %v", err)
	}

	router := api.NewRouter(execution.NewRunner(sandboxManager), handlerConfig)

	server := &http.Server{
		Addr:              ":8080",
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      45 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}

	go func() {
		log.Printf("server listening on %s", server.Addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("http server stopped with error: %v", err)
			stop()
		}
	}()

	<-ctx.Done()
	log.Print("shutting down server")

	httpCtx, cancelHTTP := context.WithTimeout(context.Background(), 10*time.Second)
	if err := server.Shutdown(httpCtx); err != nil { // shuts down http server
		log.Printf("shutdown http server: %v", err)
	}
	cancelHTTP()

	sandboxCtx, cancelSandboxes := context.WithTimeout(context.Background(), 10*time.Second)
	if err := sandboxManager.Close(sandboxCtx); err != nil { // removes any sandboxes that survived their sessions, then closes Docker.
		log.Printf("shutdown sandbox manager: %v", err)
	}
	cancelSandboxes()
}
