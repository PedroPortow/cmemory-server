package debugadapter

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	gdbmi "github.com/cyrus-and/gdb"

	"tcc-server/internal/debugger"
)

// roda dentro do container

type GDBNotification map[string]any

func (notification GDBNotification) Class() string {
	class, _ := notification["class"].(string)
	return class
}

func (notification GDBNotification) Payload() map[string]any {
	payload, _ := notification["payload"].(map[string]any)

	return payload
}

type Runtime struct {
	in  io.Reader
	out io.Writer

	gdb       *gdbmi.Gdb // instancia do debugger rodando
	commandMu sync.Mutex
	enc       *json.Encoder
	encMu     sync.Mutex

	snapshotSeq   atomic.Int64
	finishing     atomic.Bool
	lastFile      string
	lastSnapshot  *debugger.MemorySnapshot
	finalSnapshot *debugger.MemorySnapshot
}

func NewRuntime(in io.Reader, out io.Writer) *Runtime {
	return &Runtime{
		in:  in,
		out: out,
		enc: json.NewEncoder(out),
	}
}

// fica lendo comandos do stdin e emite eventos no stdout
func (runtime *Runtime) Run(ctx context.Context) error {
	scanner := bufio.NewScanner(runtime.in)

	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		var cmd Command
		if err := json.Unmarshal(scanner.Bytes(), &cmd); err != nil {
			return err
		}

		if err := runtime.handle(ctx, cmd); err != nil {
			return err
		}

	}

	return scanner.Err()
}

// processa um comando recebido
func (runtime *Runtime) handle(ctx context.Context, cmd Command) error {
	runtime.commandMu.Lock()
	defer runtime.commandMu.Unlock()

	switch cmd.Type {
	case CommandStart:
		return runtime.start(cmd.BinaryPath)
	case CommandStep:
		return runtime.step(cmd.Kind)
	case CommandInput:
		return runtime.input(cmd.Text)
	case CommandStop:
		return runtime.stop()
	default:
		return nil
	}
}

func (runtime *Runtime) emit(event debugger.Event) error {
	runtime.encMu.Lock()
	defer runtime.encMu.Unlock()

	return runtime.enc.Encode(event)
}

func printNotification(notification GDBNotification) {
	b, err := json.MarshalIndent(notification, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "gdb notification: %+v\n", notification)
		return
	}

	fmt.Fprintf(os.Stderr, "GDB notification:\n%s\n", b)
}

func (runtime *Runtime) onNotification(notification GDBNotification) {
	printNotification(notification)

	class := notification.Class()

	switch class {
	case "running":
		if runtime.finishing.Load() {
			return
		}
		if err := runtime.emit(debugger.Event{Type: debugger.EventRunning}); err != nil {
			fmt.Fprintf(os.Stderr, "emit running event: %v\n", err)
		}
	case "stopped":
		// IMPORTANTT: precisa rodar em goroutine separada!!!!!
		//
		// O callback onNotification é invocado pelo recordReader da lib, que é a MESMA goroutine que entrega
		// respostas do send
		//
		// Se algo aqui chamar CheckedSend (preciso pra buildar osnapshot de memoria), o reader fica bloqueado
		// esperando uma resposta que so ele consegue entregar e boom deadlock
		go func() {
			runtime.commandMu.Lock()
			defer runtime.commandMu.Unlock()

			event, err := runtime.buildPausedEvent(notification)
			if err != nil {
				_ = runtime.emit(debugger.Event{Type: debugger.EventError, Message: err.Error()})
				return
			}

			if event.Type != "" {
				if err := runtime.emit(event); err != nil {
					fmt.Fprintf(os.Stderr, "emit paused event: %v\n", err)
				}
			}
		}()

	default:
		fmt.Fprintf(os.Stderr, "ignored gdb notification class=%s\n", class)
	}
}

// isExitReason reports whether a gdb stopped-reason means the program ended.
// gdb emits "exited-normally", "exited" (with exit-code), "exited-signalled".
func isExitReason(reason string) bool {
	return strings.HasPrefix(reason, "exited")
}

func (runtime *Runtime) buildPausedEvent(notification GDBNotification) (debugger.Event, error) {
	payload := notification.Payload()

	reason, _ := payload["reason"].(string)

	// Program ended: no live frame to snapshot. Report exit instead of pause.
	if isExitReason(reason) {
		exitCode, _ := payload["exit-code"].(string)
		return debugger.Event{
			Type:     debugger.EventExited,
			Reason:   reason,
			ExitCode: exitCode,
			Memory:   runtime.exitSnapshot(),
		}, nil
	}

	frame, _ := payload["frame"].(map[string]any)

	file, _ := frame["file"].(string)
	function, _ := frame["func"].(string)

	line, err := gdbLine(frame["line"])
	if err != nil {
		return debugger.Event{}, err
	}

	// --frame exige --thread; programa C single-thread e sempre thread 1,
	// mas o payload do stopped ja traz o id de graca.
	threadID, _ := payload["thread-id"].(string)
	if threadID == "" {
		threadID = "1"
	}

	if function == trackerFinalizer {
		memory, snapshotErr := runtime.snapshot(runtime.lastFile, threadID, true)
		if snapshotErr == nil {
			runtime.finalSnapshot = memory
		} else {
			_ = runtime.emit(debugger.Event{Type: debugger.EventError, Message: "final memory snapshot: " + snapshotErr.Error()})
		}
		runtime.finishing.Store(true)
		if _, err := runtime.gdb.CheckedSend("exec-continue"); err != nil {
			return debugger.Event{}, fmt.Errorf("continue after final snapshot: %w", err)
		}
		return debugger.Event{}, nil
	}

	runtime.lastFile = file
	memory, err := runtime.snapshot(file, threadID, false)
	if err != nil {
		fmt.Fprintf(os.Stderr, "snapshot failed: %v\n", err)
		_ = runtime.emit(debugger.Event{Type: debugger.EventError, Message: "memory snapshot: " + err.Error()})
		memory = runtime.emptySnapshot()
	} else {
		runtime.lastSnapshot = memory
	}

	return debugger.Event{
		Type:     debugger.EventPaused,
		Reason:   reason,
		File:     file,
		Line:     line,
		Function: function,
		Memory:   memory,
	}, nil
}

// faz typrcast pro tipo correto
func gdbLine(value any) (int, error) {
	switch v := value.(type) {
	case string:
		if v == "" {
			return 0, nil
		}
		line, err := strconv.Atoi(v)
		if err != nil {
			return 0, fmt.Errorf("parse gdb line %q: %w", v, err)
		}
		return line, nil
	case float64:
		return int(v), nil
	case int:
		return v, nil
	case nil:
		return 0, nil
	default:
		return 0, fmt.Errorf("unexpected gdb line type %T", value)
	}
}
