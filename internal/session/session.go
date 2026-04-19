package session

import (
	"context"
	"encoding/json"
	"log"

	"github.com/coder/websocket"
)

type Session struct {
	conn  *websocket.Conn
	inCh  chan InMessage
	outCh chan OutMessage

	// ....
}

const bufferSize = 16

func New(conn *websocket.Conn) *Session {
	return &Session{
		conn:  conn,
		inCh:  make(chan InMessage, bufferSize),
		outCh: make(chan OutMessage, bufferSize),
	}
}

func (s *Session) Run(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	go s.readPump(ctx)
	go s.writePump(ctx)

	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-s.inCh:
			s.handle(ctx, msg)
		}
	}
}

func (s *Session) handle(ctx context.Context, msg InMessage) {
	switch msg.Type {
	default:
		log.Printf("mensagem blububububu %q", msg.Type)
	}
}

func (s *Session) readPump(ctx context.Context) {
	for {
		_, data, err := s.conn.Read(ctx)

		if err != nil {
			log.Printf("read err ->>%v", err)
			return
		}

		var msg InMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			log.Printf("unmarshal err ->> %v", err)
			continue
		}

		select {
		case s.inCh <- msg:
		case <-ctx.Done():
			return
		}
	}
}

func (s *Session) writePump(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-s.outCh:
			data, err := json.Marshal(msg)
			if err != nil {
				log.Printf("marshal err ->>: %v", err)
				continue
			}

			if err := s.conn.Write(ctx, websocket.MessageText, data); err != nil {
				log.Printf("write err ->> %v", err)
				return
			}
		}
	}
}
