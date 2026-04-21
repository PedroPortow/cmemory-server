package api

import (
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"tcc-server/internal/api/handlers"
	"tcc-server/internal/sandbox"
)

func NewRouter(sandboxManager *sandbox.Manager) http.Handler {
	router := chi.NewRouter()

	router.Use(middleware.RequestID)
	router.Use(middleware.Logger)
	router.Use(middleware.Recoverer)

	router.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "ok")
	})

	ws := &handlers.WebsocketHandler{SandboxManager: sandboxManager}
	router.Get("/ws", ws.Serve)

	return router
}
