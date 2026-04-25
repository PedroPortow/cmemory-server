package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/coder/websocket"

	"tcc-server/internal/compiler"
	"tcc-server/internal/sandbox"
)

type Session struct {
	conn      *websocket.Conn
	sessionID string

	sandbox *sandbox.Sandbox

	inCh  chan InMessage
	outCh chan OutMessage
	errCh chan error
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
	defer s.cleanup()

	sb, err := sandboxManager.Start(ctx, s.sessionID)
	if err != nil {
		log.Printf("sandbox startup failed for session => %s - %v", s.sessionID, err)
		_ = s.conn.Close(websocket.StatusInternalError, "sandbox startup failed")
		return
	}
	s.sandbox = sb

	go s.readPump(ctx)
	go s.writePump(ctx)

	s.send(OutMessage{
		Type: EventReady,
		Payload: ReadyPayload{
			SessionID: s.sessionID,
		},
	})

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
	fmt.Println(msg)
	switch msg.Type {
	case MsgStart:
		s.handleStart(ctx, msg)
	case MsgStop:
		s.reportError(nil) // cabo a brincdeira, recebvendo null lá  ta safe
	default:
		s.sendError("start", "unknown msg")
	}
}

func (s *Session) handleStart(ctx context.Context, msg InMessage) {
	payload, err := DecodePayload[StartPayload](msg)

	fmt.Println(payload)

	if err != nil {
		s.sendError("start", "invalid payload ")
		return
	}

	if payload.Source == "" {
		s.sendError("start", "source is requiredd")
		return
	}

	compileCtx, cancel := context.WithTimeout(ctx, 10*time.Second) // 10 segundin tá bom?
	defer cancel()

	c := compiler.New(s.sandbox, compiler.DefaultWorkdir)
	result, err := c.Compile(compileCtx, payload.Source)
	if err != nil {
		var compileErr *compiler.CompileError
		if errors.As(err, &compileErr) {
			s.send(OutMessage{
				Type: EventCompileError,
				Payload: CompileErrorPayload{
					Stderr: compileErr.Stderr,
				},
			})
			return
		}

		if errors.Is(compileCtx.Err(), context.DeadlineExceeded) {
			s.sendError("timeout", "compile timed out")
			return
		}

		log.Printf("compile failed for session %s: %v", s.sessionID, err)
		s.sendError("compile", "compile failed")
		return
	}

	s.send(OutMessage{
		Type: EventCompiled,
		Payload: CompiledPayload{
			SourcePath: result.SourcePath,
			BinaryPath: result.BinaryPath,
			Stdout:     result.Stdout,
			Stderr:     result.Stderr,
		},
	})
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

func (s *Session) cleanup() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := s.sandbox.Close(ctx); err != nil {
		log.Printf("sandbox CLEANUP FAILED -> %s: %v", s.sessionID, err)
	}
}

func (s *Session) reportError(err error) {
	select {
	case s.errCh <- err:
	default:
	}
}

func (s *Session) send(msg OutMessage) {
	select {
	case s.outCh <- msg:
	default:
		s.reportError(fmt.Errorf("BUIFFER CHEIO!!!!!!!!"))
	}
}

func (s *Session) sendError(code, message string) {
	s.send(OutMessage{
		Type: EventError,
		Payload: ErrorPayload{
			Code:    code,
			Message: message,
		},
	})
}
