package debugadapter

// adapter exclusiv pro gdb

import (
	"fmt"
	"io"
	"os"

	gdbmi "github.com/cyrus-and/gdb"

	"tcc-server/internal/debugger"
)

// mesmo path do Dockerfile
const (
	trackerSource    = "/opt/tracker/heap_tracker.c"
	trackerFinalizer = "__heap_tracker_finalize"
)

func (runtime *Runtime) start(binPath string) error {
	runtime.finishing.Store(false)
	runtime.lastFile = ""
	runtime.lastSnapshot = nil
	runtime.finalSnapshot = nil

	// o amigo onNotification recebe eventos assincronos do gdb
	gdb, err := gdbmi.New(func(notification map[string]any) {
		runtime.onNotification(GDBNotification(notification))
	})
	if err != nil {
		return err
	}

	runtime.gdb = gdb

	// gdb implementa io.ReadWriter pro TTY do programa alvo:
	// Read = stdout/stderr do programa, Write = stdin do programa.
	go runtime.readOutput()

	// carrega o binário e tabela de simbolos no gdb
	if _, err := runtime.gdb.CheckedSend("file-exec-and-symbols", binPath); err != nil {
		fmt.Fprintln(os.Stderr, "file-exec-and-symbols failed")
		return err
	}

	// o tracker tem -g pro GDB avaliar, mas isso faz o step entrar no wrap e o frame virar heap_tracker.c
	// mostrando nos globals o codigo de wrap, skip file nunca para dentro do tracker r
	if _, err := runtime.gdb.CheckedSend("interpreter-exec", "console", "skip file "+trackerSource); err != nil {
		fmt.Fprintf(os.Stderr, "skip tracker file failed: %v\n", err)
	}

	// TODO: mandar msg que iniciou
	if _, err := runtime.gdb.CheckedSend("break-insert", "main"); err != nil {
		fmt.Fprintln(os.Stderr, "break-insert failed")
		return err
	}
	if _, err := runtime.gdb.CheckedSend("break-insert", trackerFinalizer); err != nil {
		return fmt.Errorf("break at heap finalizer: %w", err)
	}
	// TODO: mandar msg que breakpoint
	if err := runtime.emit(debugger.Event{Type: debugger.EventStarted}); err != nil {
		return fmt.Errorf("emit started event: %w", err)
	}

	// executa e isso deve responder comn stooped ou qualer coisa ssim
	if _, err := runtime.gdb.CheckedSend("exec-run"); err != nil {
		fmt.Fprintln(os.Stderr, "exec-run failed")
		return err
	}

	return nil
}

// stepVerb mapeia cada StepKind pro comando gdb/MI correspondente.
// Único lugar onde o verbo MI vive: adicionar um passo novo = 1 entrada aqui.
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

// input escreve no stdin do programa alvo (scanf/getchar/etc).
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

// readOutput fica lendo o stdout/stderr do programa alvo (via TTY do gdb)
// e emite cada pedaço como EventOutput. Termina quando o TTY fecha (Exit).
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
