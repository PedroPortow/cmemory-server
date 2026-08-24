package worker

import (
	"fmt"
	"io"

	gdbmi "github.com/cyrus-and/gdb"

	"tcc-server/internal/debug"
)

const (
	trackerSource    = "/opt/tracker/heap_tracker.c"
	trackerFinalizer = "__heap_tracker_finalize"
)

func initializeGDB(callback func(map[string]any)) (gdbSession, error) {
	return gdbmi.New(callback)
}

func (runtime *Runtime) start(binaryPath string) error {
	runtime.finishing = false
	runtime.lastSnapshot = nil
	runtime.finalSnapshot = nil

	// todo: melhorar isso

	if _, err := runtime.send("file-exec-and-symbols", binaryPath); err != nil {
		return fmt.Errorf("load binary %s: %w", binaryPath, err)
	}

	for _, setting := range [][]string{{"print", "elements", "0"}, {"print", "repeats", "0"}} {
		if _, err := runtime.send("gdb-set", setting...); err != nil {
			warn("gdb-set", "setting", setting, "err", err)
		}
	}
	if _, err := runtime.send("interpreter-exec", "console", "source "+pythonBootstrap); err != nil {
		return fmt.Errorf("load %s: %w", pythonBootstrap, err)
	}

	if _, err := runtime.send("interpreter-exec", "console", "skip file "+trackerSource); err != nil {
		warn("skip tracker file", "err", err)
	}

	if _, err := runtime.send("break-insert", "main"); err != nil {
		return fmt.Errorf("break at main: %w", err)
	}

	if _, err := runtime.send("break-insert", trackerFinalizer); err != nil {
		return fmt.Errorf("break at heap finalizer: %w", err)
	}

	if err := runtime.emit(debug.Event{Type: debug.EventStarted}); err != nil {
		return fmt.Errorf("emit started event: %w", err)
	}

	if _, err := runtime.send("exec-run"); err != nil {
		return fmt.Errorf("run: %w", err)
	}

	return nil
}

var stepCommands = map[debug.StepKind]string{
	debug.StepOver: "exec-next",
	debug.StepInto: "exec-step",
	debug.StepOut:  "exec-finish",
	debug.StepCont: "exec-continue",
}

func (runtime *Runtime) step(kind debug.StepKind) error {
	verb, ok := stepCommands[kind]
	if !ok {
		return fmt.Errorf("unknown step kind %q", kind)
	}
	_, err := runtime.send(verb)
	return err
}

func (runtime *Runtime) input(text string) error {
	if _, err := io.WriteString(runtime.gdb, text); err != nil {
		return fmt.Errorf("write target stdin: %w", err)
	}
	return nil
}

func (runtime *Runtime) readOutput() {
	buf := make([]byte, 4096) // validar esse tamanho do buffer
	for {
		n, err := runtime.gdb.Read(buf)
		if n > 0 {
			chunk := append([]byte(nil), buf[:n]...)
			select {
			case runtime.output <- chunk:
			case <-runtime.done:
				return
			}
		}
		if err != nil {
			return
		}
	}
}
