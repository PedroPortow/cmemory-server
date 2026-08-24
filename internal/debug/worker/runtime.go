package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"

	"tcc-server/internal/debug"
)

type GDBNotification map[string]any

// TODO: Melhorar essa baagunca
func (notification GDBNotification) Class() string {
	class, _ := notification["class"].(string)
	return class
}

func (notification GDBNotification) Payload() map[string]any {
	payload, _ := notification["payload"].(map[string]any)
	return payload
}

type gdbSession interface {
	io.ReadWriter
	CheckedSend(string, ...string) (map[string]any, error)
	Exit() error
}

type gdbFactory func(func(map[string]any)) (gdbSession, error)

type commandResult struct {
	command debug.Command
	err     error
	eof     bool
}

// TODO: MELHORAR ESSA ESTRUTURA E DOCUMENTAR MELHOR AS FUNCOES

type Runtime struct {
	in  io.Reader
	enc *json.Encoder

	newGDB gdbFactory
	gdb    gdbSession

	done          chan struct{}
	notifications chan GDBNotification
	output        chan []byte
	exitOnce      sync.Once

	snapshotSeq   int64
	finishing     bool
	lastSnapshot  *debug.MemorySnapshot
	finalSnapshot *debug.MemorySnapshot
}

func NewRuntime(in io.Reader, out io.Writer) *Runtime {
	return newRuntime(in, out, initializeGDB)
}

func newRuntime(in io.Reader, out io.Writer, factory gdbFactory) *Runtime {
	return &Runtime{
		in:            in,
		enc:           json.NewEncoder(out),
		newGDB:        factory,
		done:          make(chan struct{}),
		notifications: make(chan GDBNotification, 64),
		output:        make(chan []byte, 16),
	}
}

// Run starts the binary immediately, then owns all mutable GDB state until the
// command stream, context, or inferior program ends.
func (runtime *Runtime) Run(ctx context.Context, binaryPath string) error {
	err := runtime.run(ctx, binaryPath)

	if err == nil || errors.Is(err, context.Canceled) {
		return err
	}
	if emitErr := runtime.emitMessage(debug.FailureMessage(err.Error())); emitErr != nil {
		return errors.Join(err, fmt.Errorf("emit terminal worker failure: %w", emitErr))
	}
	return err
}

func (runtime *Runtime) run(ctx context.Context, binaryPath string) error {
	if binaryPath == "" {
		return errors.New("binary path is required")
	}

	gdb, err := runtime.newGDB(runtime.enqueueNotification)
	if err != nil {
		return fmt.Errorf("start gdb: %w", err)
	}
	runtime.gdb = gdb
	defer runtime.exitGDB()
	defer close(runtime.done)

	go runtime.readOutput()
	if err := runtime.start(binaryPath); err != nil {
		return err
	}

	commands := make(chan commandResult)
	go runtime.decodeCommands(commands)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case result := <-commands:
			if result.eof {
				return nil
			}
			if result.err != nil {
				return fmt.Errorf("decode command: %w", result.err)
			}

			if err := runtime.handle(result.command); err != nil {
				return fmt.Errorf("handle %s command: %w", result.command.Type, err)
			}
		case notification := <-runtime.notifications:
			exited, err := runtime.handleNotification(notification)
			if err != nil {
				if emitErr := runtime.emit(debug.Event{Type: debug.EventError, Message: err.Error()}); emitErr != nil {
					return emitErr
				}
				continue
			}
			if exited {
				return nil
			}
		case output := <-runtime.output:
			if err := runtime.emit(debug.Event{Type: debug.EventOutput, Output: string(output)}); err != nil {
				return fmt.Errorf("emit target output: %w", err)
			}
		}
	}
}

func (runtime *Runtime) decodeCommands(results chan<- commandResult) {
	decoder := json.NewDecoder(runtime.in)
	decoder.DisallowUnknownFields()
	for {
		var command debug.Command

		err := decoder.Decode(&command)
		result := commandResult{command: command, err: err, eof: errors.Is(err, io.EOF)}

		select {
		case results <- result:
		case <-runtime.done:
			return
		}

		if err != nil {
			return
		}
	}
}

func (runtime *Runtime) handle(command debug.Command) error {
	switch command.Type {
	case debug.CommandStep:
		return runtime.step(command.Kind)
	case debug.CommandInput:
		return runtime.input(command.Text)
	default:
		return fmt.Errorf("unknown command type %q", command.Type)
	}
}

func (runtime *Runtime) emit(event debug.Event) error {
	return runtime.emitMessage(debug.EventMessage(event))
}

func (runtime *Runtime) emitMessage(message debug.Message) error {
	return runtime.enc.Encode(message)
}

func (runtime *Runtime) enqueueNotification(notification map[string]any) {
	select {
	case runtime.notifications <- GDBNotification(notification):
	case <-runtime.done:
	}
}

func (runtime *Runtime) handleNotification(notification GDBNotification) (bool, error) {
	switch notification.Class() {
	case "running":
		if runtime.finishing {
			return false, nil
		}
		return false, runtime.emit(debug.Event{Type: debug.EventRunning})
	case "stopped":
		event, err := runtime.buildPausedEvent(notification)
		if err != nil {
			return false, err
		}
		if event.Type == "" {
			return false, nil
		}
		if err := runtime.emit(event); err != nil {
			return false, err
		}
		return event.Type == debug.EventExited, nil
	default:
		return false, nil
	}
}

func isExitReason(reason string) bool { return strings.HasPrefix(reason, "exited") }

func (runtime *Runtime) buildPausedEvent(notification GDBNotification) (debug.Event, error) {
	payload := notification.Payload()
	reason, _ := payload["reason"].(string)
	// if isExitReason(reason) {
	// 	exitCode, _ := payload["exit-code"].(string)
	// 	return debug.Event{
	// 		Type: debug.EventExited, Reason: reason, ExitCode: exitCode,
	// 		Memory: runtime.bestExitSnapshot(),
	// 	}, nil
	// }

	frame, _ := payload["frame"].(map[string]any)
	file, _ := frame["file"].(string)
	function, _ := frame["func"].(string)
	line, err := gdbLine(frame["line"])
	if err != nil {
		return debug.Event{}, err
	}
	if function == trackerFinalizer {
		memory, snapshotErr := runtime.snapshot(true)
		if snapshotErr == nil {
			runtime.finalSnapshot = memory
		} else if err := runtime.emit(debug.Event{Type: debug.EventError, Message: "final memory snapshot: " + snapshotErr.Error()}); err != nil {
			return debug.Event{}, err
		}
		runtime.finishing = true
		if _, err := runtime.send("exec-continue"); err != nil {
			return debug.Event{}, fmt.Errorf("continue after final snapshot: %w", err)
		}
		return debug.Event{}, nil
	}

	memory, err := runtime.snapshot(false)
	if err != nil {
		warn("snapshot failed", "file", file, "err", err)
		if emitErr := runtime.emit(debug.Event{Type: debug.EventError, Message: "memory snapshot: " + err.Error()}); emitErr != nil {
			return debug.Event{}, emitErr
		}
		memory = runtime.emptySnapshot()
	} else {
		runtime.lastSnapshot = memory
	}

	return debug.Event{
		Type: debug.EventPaused, Reason: reason, File: file, Line: line,
		Function: function, Memory: memory,
	}, nil
}

func (runtime *Runtime) exitGDB() {
	runtime.exitOnce.Do(func() {
		if runtime.gdb != nil {
			if err := runtime.gdb.Exit(); err != nil {
				warn("exit gdb", "err", err)
			}
		}
	})
}
