package session

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/coder/websocket"

	"tcc-server/internal/compiler"
	"tcc-server/internal/debugadapter"
	"tcc-server/internal/debugger"
	"tcc-server/internal/sandbox"
)

const (
	bufferSize     = 16
	compileTimeout = 10 * time.Second
	cleanupTimeout = 5 * time.Second
)

type codeCompiler interface {
	Compile(context.Context, string) (*compiler.CompileResult, error)
}

type Session struct {
	conn        *websocket.Conn
	sessionID   string
	idleTimeout time.Duration

	ctx    context.Context
	cancel context.CancelFunc

	sandbox *sandbox.Sandbox
	debug   debugger.Debugger

	compiledBinaryPath string
	compiler           codeCompiler
	startDebugger      func(context.Context) (debugger.Debugger, error)

	readWG sync.WaitGroup

	inCh         chan incomingMessage
	debugUpdates <-chan debugger.Update
	writeMessage func(context.Context, OutMessage) error
}

func New(conn *websocket.Conn, sessionID string, idleTimeout time.Duration) *Session {
	session := &Session{
		conn:        conn,
		sessionID:   sessionID,
		idleTimeout: idleTimeout,
		ctx:         context.Background(),
		inCh:        make(chan incomingMessage, bufferSize),
	}
	session.writeMessage = session.writeWebSocketMessage
	return session
}

func (session *Session) Run(ctx context.Context, sandboxManager *sandbox.Manager) {
	ctx, cancel := context.WithCancel(ctx)
	session.ctx = ctx
	session.cancel = cancel
	defer session.close()

	sb, err := sandboxManager.Start(ctx, session.sessionID)
	if err != nil {
		log.Printf("start sandbox for session %s: %v", session.sessionID, err)
		_ = session.conn.Close(websocket.StatusInternalError, "sandbox startup failed")
		return
	}
	session.sandbox = sb
	session.compiler = compiler.New(sb)
	session.startDebugger = func(ctx context.Context) (debugger.Debugger, error) {
		return debugadapter.Start(ctx, sb)
	}

	session.readWG.Add(1)
	go session.readPump(ctx)

	session.send(OutMessage{
		Type:    EventReady,
		Payload: ReadyPayload{SessionID: session.sessionID},
	})

	idleTimer, idle := newIdleTimer(session.idleTimeout)
	if idleTimer != nil {
		defer idleTimer.Stop()
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-idle:
			_ = session.conn.Close(websocket.StatusPolicyViolation, "session idle timeout")
			return
		case incoming, ok := <-session.inCh:
			if !ok {
				return
			}
			if incoming.err != nil {
				if errors.Is(incoming.err, errInvalidJSON) {
					session.sendError("message", "invalid JSON message")
					continue
				}
				logTransportError(session.sessionID, incoming.err)
				return
			}
			resetIdleTimer(idleTimer, session.idleTimeout)
			session.handle(ctx, incoming.message)
		case update, ok := <-session.debugUpdates:
			if !ok {
				session.debugUpdates = nil
				session.stopDebugger()
				continue
			}
			if update.Err != nil {
				log.Printf("debug runtime failed for session %s: %v", session.sessionID, update.Err)
				session.stopDebugger()
				session.sendError("debug", update.Err.Error())
				continue
			}
			session.sendDebuggerEvent(update.Event)
		}
	}
}

func newIdleTimer(timeout time.Duration) (*time.Timer, <-chan time.Time) {
	if timeout <= 0 {
		return nil, nil
	}
	timer := time.NewTimer(timeout)
	return timer, timer.C
}

func resetIdleTimer(timer *time.Timer, timeout time.Duration) {
	if timer == nil {
		return
	}
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
	timer.Reset(timeout)
}

func (session *Session) handle(ctx context.Context, msg InMessage) {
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
		session.cancel()
	default:
		session.sendError("message", "unknown message type")
	}
}

func (session *Session) start(ctx context.Context, msg InMessage) {
	session.stopDebugger()
	session.compiledBinaryPath = ""

	payload, err := DecodePayload[StartPayload](msg)
	if err != nil {
		session.sendError("compile", "invalid start payload")
		return
	}
	if payload.Source == "" {
		session.sendError("compile", "source is required")
		return
	}
	if session.compiler == nil {
		session.sendError("compile", "compiler is unavailable")
		return
	}

	compileCtx, cancel := context.WithTimeout(ctx, compileTimeout)
	defer cancel()

	result, err := session.compiler.Compile(compileCtx, payload.Source)
	if err != nil {
		var compileErr *compiler.CompileError
		if errors.As(err, &compileErr) {
			session.send(OutMessage{
				Type:    EventCompileError,
				Payload: CompileErrorPayload{Stderr: compileErr.Stderr},
			})
			return
		}
		if errors.Is(compileCtx.Err(), context.DeadlineExceeded) {
			session.sendError("timeout", "compile timed out")
			return
		}
		if errors.Is(compileCtx.Err(), context.Canceled) {
			return
		}

		log.Printf("compile failed for session %s: %v", session.sessionID, err)
		session.sendError("compile", "compile failed")
		return
	}

	session.compiledBinaryPath = result.BinaryPath
	session.send(OutMessage{
		Type: EventCompiled,
		Payload: CompiledPayload{
			SourcePath: result.SourcePath,
			BinaryPath: result.BinaryPath,
			Stdout:     result.Stdout,
			Stderr:     result.Stderr,
		},
	})
}

func (session *Session) startDebug(ctx context.Context) {
	if session.compiledBinaryPath == "" {
		session.sendError("debug", "no compiled binary")
		return
	}
	if session.startDebugger == nil {
		session.sendError("debug", "debug runtime is unavailable")
		return
	}

	session.stopDebugger()
	client, err := session.startDebugger(ctx)
	if err != nil {
		log.Printf("start debug runtime for session %s: %v", session.sessionID, err)
		session.sendError("debug", "start debug runtime failed")
		return
	}

	session.debug = client
	session.debugUpdates = client.Updates()

	if err := client.Start(session.compiledBinaryPath); err != nil {
		log.Printf("start debug program for session %s: %v", session.sessionID, err)
		session.stopDebugger()
		session.sendError("debug", "start debug failed")
	}
}

func (session *Session) step(kind debugger.StepKind) {
	if session.debug == nil {
		session.sendError("debug", "debugger is not running")
		return
	}
	if err := session.debug.Step(kind); err != nil {
		log.Printf("debug step %q failed for session %s: %v", kind, session.sessionID, err)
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
		log.Printf("debug input failed for session %s: %v", session.sessionID, err)
		session.sendError("debug", "debug input failed")
	}
}

func (session *Session) stopDebug() {
	if session.debug == nil {
		return
	}
	if err := session.debug.Stop(); err != nil {
		log.Printf("stop debug program for session %s: %v", session.sessionID, err)
	}
	session.stopDebugger()
}

func (session *Session) stopDebugger() {
	session.debugUpdates = nil
	if session.debug != nil {
		if err := session.debug.Close(); err != nil {
			log.Printf("close debug runtime for session %s: %v", session.sessionID, err)
		}
		session.debug = nil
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
				Memory:   event.Memory,
			},
		})
	case debugger.EventOutput:
		session.send(OutMessage{Type: EventDebugOutput, Payload: DebugOutputPayload{Output: event.Output}})
	case debugger.EventError:
		session.sendError("debug", event.Message)
	default:
		log.Printf("ignore debug runtime event %q for session %s", event.Type, session.sessionID)
	}
}

func (session *Session) send(msg OutMessage) {
	session.sendContext(session.ctx, msg)
}

func (session *Session) sendContext(ctx context.Context, msg OutMessage) {
	if err := session.writeMessage(ctx, msg); err != nil {
		log.Printf("write websocket message for session %s: %v", session.sessionID, err)
		if session.cancel != nil {
			session.cancel()
		}
	}
}

func (session *Session) sendError(code, message string) {
	session.send(OutMessage{
		Type:    EventError,
		Payload: ErrorPayload{Code: code, Message: message},
	})
}

func (session *Session) close() {
	session.cancel()
	if session.conn != nil {
		session.conn.CloseNow()
	}
	session.stopDebugger()
	session.readWG.Wait()

	if session.sandbox == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	if err := session.sandbox.Close(ctx); err != nil {
		log.Printf("clean sandbox for session %s: %v", session.sessionID, err)
	}
}
