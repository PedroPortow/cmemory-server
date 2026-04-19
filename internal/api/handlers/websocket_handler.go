package handlers

import (
	"log"
	"net/http"

	"github.com/coder/websocket"

	"tcc-server/internal/session"
)

type WebsocketHandler struct{}

func (h *WebsocketHandler) Serve(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		OriginPatterns: []string{"*"}, // todo: check docs for more options and
	})

	if err != nil {
		log.Printf("erro aqui nada ver em s%v", err)
		return
	}
	defer conn.CloseNow()

	log.Printf("client connectou -> %s", r.RemoteAddr)
	session.New(conn).Run(r.Context())
	log.Printf("client desconectou <- %s", r.RemoteAddr)
}
