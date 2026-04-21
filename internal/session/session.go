package session

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/coder/websocket"

	"tcc-server/internal/sandbox"
)

// Session owns the websocket connection and, once started, the running sandbox.
type Session struct {
	conn      *websocket.Conn
	sessionID string
	sandbox   *sandbox.Sandbox
	inCh      chan InMessage
	outCh     chan OutMessage
	errCh     chan error
}

const bufferSize = 16

func New(conn *websocket.Conn, sessionID string) *Session {
	return &Session{
		conn:      conn,
		sessionID: sessionID,
		inCh:      make(chan InMessage, bufferSize),
		outCh:     make(chan OutMessage, bufferSize),
		errCh:     make(chan error, 2),
	}
}

func (s *Session) Run(ctx context.Context, sandboxManager *sandbox.Manager) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer s.cleanupSandbox()

	sb, err := sandboxManager.Start(ctx, s.sessionID)
	if err != nil {
		log.Printf("sandbox startup failed for session => %s - %v", s.sessionID, err)
		_ = s.conn.Close(websocket.StatusInternalError, "sandbox startup failed")
		return
	}
	s.sandbox = sb

	go s.readPump(ctx)
	go s.writePump(ctx)

	for {
		select {
		case <-ctx.Done():
			return
		case err := <-s.errCh:
			if err != nil {
				log.Printf("session %s stopped: %v", s.sessionID, err)
			}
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
			s.reportError(err)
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
				s.reportError(err)
				return
			}
		}
	}
}

func (s *Session) cleanupSandbox() {
	if s.sandbox == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := s.sandbox.Close(ctx); err != nil {
		log.Printf("sandbox cleanup failed for session %s: %v", s.sessionID, err)
	}
}

func (s *Session) reportError(err error) {
	select {
	case s.errCh <- err:
	default:
	}
}
