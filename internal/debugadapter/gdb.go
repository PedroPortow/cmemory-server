package debugadapter

import (
	"fmt"
	"io"
	"os"

	gdbmi "github.com/cyrus-and/gdb"

	"tcc-server/internal/debugger"
)

const (
	trackerSource    = "/opt/tracker/heap_tracker.c"
	trackerFinalizer = "__heap_tracker_finalize"
)

func (runtime *Runtime) start(binPath string) error {
	runtime.finishing.Store(false)
	runtime.lastFile = ""
	runtime.lastSnapshot = nil
	runtime.finalSnapshot = nil

	gdb, err := gdbmi.New(func(notification map[string]any) {
		runtime.onNotification(GDBNotification(notification))
	})
	if err != nil {
		return err
	}

	runtime.gdb = gdb

	// GDB exposes the target TTY as an io.ReadWriter.
	go runtime.readOutput()

	if _, err := runtime.gdb.CheckedSend("file-exec-and-symbols", binPath); err != nil {
		fmt.Fprintln(os.Stderr, "file-exec-and-symbols failed")
		return err
	}

	// The tracker includes debug symbols for inspection, but stepping into its
	// wrappers would expose implementation frames to the user.
	if _, err := runtime.gdb.CheckedSend("interpreter-exec", "console", "skip file "+trackerSource); err != nil {
		fmt.Fprintf(os.Stderr, "skip tracker file failed: %v\n", err)
	}

	if _, err := runtime.gdb.CheckedSend("break-insert", "main"); err != nil {
		fmt.Fprintln(os.Stderr, "break-insert failed")
		return err
	}
	if _, err := runtime.gdb.CheckedSend("break-insert", trackerFinalizer); err != nil {
		return fmt.Errorf("break at heap finalizer: %w", err)
	}
	if err := runtime.emit(debugger.Event{Type: debugger.EventStarted}); err != nil {
		return fmt.Errorf("emit started event: %w", err)
	}

	if _, err := runtime.gdb.CheckedSend("exec-run"); err != nil {
		fmt.Fprintln(os.Stderr, "exec-run failed")
		return err
	}

	return nil
}

// stepVerb is the single mapping from protocol steps to GDB/MI commands.
var stepVerb = map[debugger.StepKind]string{
	debugger.StepOver: "exec-next",
	debugger.StepInto: "exec-step",
	debugger.StepOut:  "exec-finish",
	debugger.StepCont: "exec-continue",
}

func (runtime *Runtime) step(kind debugger.StepKind) error {
	if runtime.gdb == nil {
		return fmt.Errorf("gdb is not started")
	}

	verb, ok := stepVerb[kind]
	if !ok {
		return fmt.Errorf("unknown step kind %q", kind)
	}

	if _, err := runtime.gdb.CheckedSend(verb); err != nil {
		return err
	}

	return nil
}

func (runtime *Runtime) input(text string) error {
	if runtime.gdb == nil {
		return fmt.Errorf("gdb is not started")
	}

	if _, err := io.WriteString(runtime.gdb, text); err != nil {
		return fmt.Errorf("write target stdin: %w", err)
	}

	return nil
}

func (runtime *Runtime) stop() error {
	if runtime.gdb == nil {
		return nil
	}

	return runtime.gdb.Exit()
}

// readOutput forwards target TTY output until GDB closes it.
func (runtime *Runtime) readOutput() {
	buf := make([]byte, 4096)
	for {
		n, err := runtime.gdb.Read(buf)
		if n > 0 {
			if emitErr := runtime.emit(debugger.Event{
				Type:   debugger.EventOutput,
				Output: string(buf[:n]),
			}); emitErr != nil {
				fmt.Fprintf(os.Stderr, "emit output event: %v\n", emitErr)
			}
		}
		if err != nil {
			return
		}
	}
}
