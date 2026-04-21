package handlers

import (
	"log"
	"net/http"

	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5/middleware"

	"tcc-server/internal/sandbox"
	"tcc-server/internal/session"
)

type WebsocketHandler struct {
	SandboxManager *sandbox.Manager
}

func (h *WebsocketHandler) Serve(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		OriginPatterns: []string{"*"}, // todo: check docs for more options and
	})

	if err != nil {
		log.Printf("websocket accept: %v", err)
		return
	}
	defer conn.CloseNow()

	log.Printf("client connected -> %s", r.RemoteAddr)
	session.New(conn, middleware.GetReqID(r.Context())).Run(r.Context(), h.SandboxManager)
	log.Printf("client disconnected <- %s", r.RemoteAddr)
}
