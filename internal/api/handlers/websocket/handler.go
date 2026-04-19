package websocket

import (
	"log"
	"net/http"

	"github.com/coder/websocket"
)

type Handler struct{}

func (h *Handler) ServeWS(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		OriginPatterns: []string{"*"}, // todo: check docs for more options and
	})

	if err != nil {
		log.Printf("erro aqui nada ver em s%v", err)
		return
	}
	defer conn.CloseNow()

	log.Printf("client connectou -> %s", r.RemoteAddr)
	newSession(conn).Run(r.Context())
	log.Printf("client desconectou <- %s", r.RemoteAddr)
}
