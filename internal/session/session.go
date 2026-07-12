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
	"tcc-server/internal/debugadapter"
	"tcc-server/internal/debugger"
	"tcc-server/internal/sandbox"
)

type Session struct {
	conn      *websocket.Conn
	sessionID string

	sandbox *sandbox.Sandbox
	debug   debugger.Debugger

	binaryPath string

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

func (session *Session) Run(ctx context.Context, sandboxManager *sandbox.Manager) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer session.cleanup()

	sb, err := sandboxManager.Start(ctx, session.sessionID)
	if err != nil {
		log.Printf("sandbox startup failed for session => %s - %v", session.sessionID, err)
		_ = session.conn.Close(websocket.StatusInternalError, "sandbox startup failed")
		return
	}
	session.sandbox = sb

	go session.readPump(ctx)
	go session.writePump(ctx)

	session.send(OutMessage{
		Type: EventReady,
		Payload: ReadyPayload{
			SessionID: session.sessionID,
		},
	})

	for {
		select {
		case <-ctx.Done():
			return
		case err := <-session.errCh:
			if err != nil {
				log.Printf("session %s stopped: %v", session.sessionID, err)
			}
			return
		case msg := <-session.inCh:
			session.handle(ctx, msg)
		}
	}
}

func (session *Session) handle(ctx context.Context, msg InMessage) {
	fmt.Println(msg)
	switch msg.Type {
	case MsgStart:
		session.start(ctx, msg)
	case MsgStartDebug:
		session.startDebug(ctx)
	case MsgDebugNext:
		session.step(debugger.StepOver)
	case MsgDebugStepInto:
		session.step(debugger.StepInto)
	case MsgDebugStepOut:
		session.step(debugger.StepOut)
	case MsgDebugContinue:
		session.step(debugger.StepCont)
	case MsgDebugInput:
		session.debugInput(msg)
	case MsgStopDebug:
		session.stopDebug()
	case MsgStop:
		session.reportError(nil) // cabo a brincdeira, recebvendo null lá  ta safe
	default:
		session.sendError("start", "unknown msg")
	}
}

func (session *Session) start(ctx context.Context, msg InMessage) {
	payload, err := DecodePayload[StartPayload](msg)

	fmt.Println(payload)

	if err != nil {
		session.sendError("start", "invalid payload ")
		return
	}

	if payload.Source == "" {
		session.sendError("start", "source is requiredd")
		return
	}

	compileCtx, cancel := context.WithTimeout(ctx, 10*time.Second) // 10 segundin tá bom?
	defer cancel()

	c := compiler.New(session.sandbox, compiler.DefaultWorkdir)
	result, err := c.Compile(compileCtx, payload.Source)
	if err != nil {
		var compileErr *compiler.CompileError
		if errors.As(err, &compileErr) {
			session.send(OutMessage{
				Type: EventCompileError,
				Payload: CompileErrorPayload{
					Stderr: compileErr.Stderr,
				},
			})
			return
		}

		if errors.Is(compileCtx.Err(), context.DeadlineExceeded) {
			session.sendError("timeout", "compile timed out")
			return
		}

		log.Printf("compile failed for session %s: %v", session.sessionID, err)
		session.sendError("compile", "compile failed")
		return
	}

	session.send(OutMessage{
		Type: EventCompiled,
		Payload: CompiledPayload{
			SourcePath: result.SourcePath,
			BinaryPath: result.BinaryPath,
			Stdout:     result.Stdout,
			Stderr:     result.Stderr,
		},
	})

	session.binaryPath = result.BinaryPath
}

func (session *Session) startDebug(ctx context.Context) {
	if session.binaryPath == "" {
		session.sendError("debug", "no compiled binary")
		return
	}

	if session.debug != nil {
		_ = session.debug.Close()
		session.debug = nil
	}

	client, err := debugadapter.Start(ctx, session.sandbox)
	if err != nil {
		log.Printf("start debug runtime failed for session %s: %v", session.sessionID, err)
		session.sendError("debug", "start debug runtime failed")
		return
	}

	session.debug = client
	go session.watchDebuggerEvents(ctx, client)

	if err := client.Start(session.binaryPath); err != nil {
		log.Printf("send start to debug runtime failed for session %s: %v", session.sessionID, err)
		session.sendError("debug", "start debug failed")
	}
}

func (session *Session) step(kind debugger.StepKind) {
	if session.debug == nil {
		session.sendError("debug", "debugger is not running")
		return
	}

	if err := session.debug.Step(kind); err != nil {
		log.Printf("send step %q to debug runtime failed for session %s: %v", kind, session.sessionID, err)
		session.sendError("debug", "debug step failed")
	}
}

func (session *Session) debugInput(msg InMessage) {
	if session.debug == nil {
		session.sendError("debug", "debugger is not running")
		return
	}

	payload, err := DecodePayload[InputPayload](msg)
	if err != nil {
		session.sendError("debug", "invalid input payload")
		return
	}

	if err := session.debug.Input(payload.Text); err != nil {
		log.Printf("send input to debug runtime failed for session %s: %v", session.sessionID, err)
		session.sendError("debug", "debug input failed")
	}
}

func (session *Session) stopDebug() {
	if session.debug == nil {
		return
	}

	if err := session.debug.Stop(); err != nil {
		log.Printf("send stop to debug runtime failed for session %s: %v", session.sessionID, err)
	}
	_ = session.debug.Close()
	session.debug = nil
}

func (session *Session) watchDebuggerEvents(ctx context.Context, client debugger.Debugger) {
	for {
		select {
		case <-ctx.Done():
			return
		case err := <-client.Errors():
			if err != nil {
				log.Printf("debug runtime failed for session %s: %v", session.sessionID, err)
				session.sendError("debug", err.Error())
			}
		case event, ok := <-client.Events():
			if !ok {
				return
			}
			session.sendDebuggerEvent(event)
		}
	}
}

func (session *Session) sendDebuggerEvent(event debugger.Event) {
	switch event.Type {
	case debugger.EventStarted:
		session.send(OutMessage{Type: EventDebugStarted, Payload: struct{}{}})
	case debugger.EventRunning:
		session.send(OutMessage{Type: EventDebugRunning, Payload: struct{}{}})
	case debugger.EventPaused:
		session.send(OutMessage{
			Type: EventDebugPaused,
			Payload: DebugPausedPayload{
				Reason:   event.Reason,
				File:     event.File,
				Line:     event.Line,
				Function: event.Function,
				Memory:   event.Memory,
			},
		})
	case debugger.EventExited:
		session.send(OutMessage{
			Type: EventDebugExited,
			Payload: DebugExitedPayload{
				Reason:   event.Reason,
				ExitCode: event.ExitCode,
			},
		})
	case debugger.EventOutput:
		session.send(OutMessage{
			Type:    EventDebugOutput,
			Payload: DebugOutputPayload{Output: event.Output},
		})
	case debugger.EventError:
		session.sendError("debug", event.Message)
	default:
		log.Printf("ignored debug runtime event for session %s: %s", session.sessionID, event.Type)
	}
}

func (session *Session) readPump(ctx context.Context) {
	for {
		_, data, err := session.conn.Read(ctx)

		if err != nil {
			session.reportError(err)
			return
		}

		var msg InMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			continue
		}

		select {
		case session.inCh <- msg:
		case <-ctx.Done():
			return
		}
	}
}

func (session *Session) writePump(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-session.outCh:
			data, err := json.Marshal(msg)
			if err != nil {
				log.Printf("marshal err ->>: %v", err)
				continue
			}

			if err := session.conn.Write(ctx, websocket.MessageText, data); err != nil {
				session.reportError(err)
				return
			}
		}
	}
}

func (session *Session) cleanup() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if session.debug != nil {
		_ = session.debug.Close()
	}

	if session.sandbox == nil {
		return
	}

	if err := session.sandbox.Close(ctx); err != nil {
		log.Printf("sandbox CLEANUP FAILED -> %s: %v", session.sessionID, err)
	}
}

func (session *Session) reportError(err error) {
	select {
	case session.errCh <- err:
	default:
	}
}

func (session *Session) send(msg OutMessage) {
	select {
	case session.outCh <- msg:
	default:
		session.reportError(fmt.Errorf("BUIFFER CHEIO!!!!!!!!"))
	}
}

func (session *Session) sendError(code, message string) {
	session.send(OutMessage{
		Type: EventError,
		Payload: ErrorPayload{
			Code:    code,
			Message: message,
		},
	})
}
