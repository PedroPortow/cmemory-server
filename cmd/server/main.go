package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"tcc-server/internal/api"
	"tcc-server/internal/execution"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	log.SetFlags(log.Ltime)

	cfg := api.DefaultConfig()
	if origins := os.Getenv("ALLOWED_ORIGINS"); origins != "" {
		cfg.AllowedOrigins = append(cfg.AllowedOrigins, strings.Split(origins, ",")...)
	}

	poolSize, err := strconv.Atoi(os.Getenv("POOL_SIZE"))
	if err != nil {
		log.Fatal("POOL_SIZE: ", err)
	}

	workers, err := execution.NewPool(poolSize)
	if err != nil {
		log.Fatal(err)
	}

	router := api.NewRouter(cfg, execution.NewCache(os.Getenv("REDIS_ADDR")), workers)

	server := &http.Server{
		Addr:              ":8080",
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      40 * time.Second,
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
}
