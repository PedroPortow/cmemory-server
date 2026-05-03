package debugadapter

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"sync"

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

	gdb   *gdbmi.Gdb // instancia do debugger rodando
	enc   *json.Encoder
	encMu sync.Mutex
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
	switch cmd.Type {
	case CommandStart:
		return runtime.start(cmd.BinaryPath)
	case CommandNext:
		return runtime.next()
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
		if err := runtime.emit(debugger.Event{Type: debugger.EventRunning}); err != nil {
			fmt.Fprintf(os.Stderr, "emit running event: %v\n", err)
		}
	case "stopped":
		event, err := pausedEventFromStopped(notification)
		if err != nil {
			_ = runtime.emit(debugger.Event{Type: debugger.EventError, Message: err.Error()})
			return
		}

		if err := runtime.emit(event); err != nil {
			fmt.Fprintf(os.Stderr, "emit paused event: %v\n", err)
		}

	default:
		fmt.Fprintf(os.Stderr, "ignored gdb notification class=%s\n", class)
	}
}

func pausedEventFromStopped(notification GDBNotification) (debugger.Event, error) {
	payload := notification.Payload()

	reason, _ := payload["reason"].(string)
	frame, _ := payload["frame"].(map[string]any)

	file, _ := frame["file"].(string)
	function, _ := frame["func"].(string)

	line, err := gdbLine(frame["line"])
	if err != nil {
		return debugger.Event{}, err
	}

	return debugger.Event{
		Type:     debugger.EventPaused,
		Reason:   reason,
		File:     file,
		Line:     line,
		Function: function,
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
