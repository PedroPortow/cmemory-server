package debugadapter

// adapter exclusiv pro gdb

import (
	"fmt"
	"os"

	gdbmi "github.com/cyrus-and/gdb"

	"tcc-server/internal/debugger"
)

func (runtime *Runtime) start(binPath string) error {

	// o amigo onNotification recebe eventos assincronos do gdb
	gdb, err := gdbmi.New(func(notification map[string]any) {
		runtime.onNotification(GDBNotification(notification))
	})
	if err != nil {
		return err
	}

	runtime.gdb = gdb

	// go r.readOutput()

	// carrega o binário e tabela de simbolos no gdb
	if _, err := runtime.gdb.CheckedSend("file-exec-and-symbols", binPath); err != nil {
		fmt.Fprintln(os.Stderr, "file-exec-and-symbols failed")
		return err
	}

	// TODO: mandar msg que iniciou
	if _, err := runtime.gdb.CheckedSend("break-insert", "main"); err != nil {
		fmt.Fprintln(os.Stderr, "break-insert failed")
		return err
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

func (runtime *Runtime) next() error {
	if runtime.gdb == nil {
		return fmt.Errorf("gdb is not started")
	}

	if _, err := runtime.gdb.CheckedSend("exec-next"); err != nil {
		return err
	}

	return nil
}

func (runtime *Runtime) stop() error {
	if runtime.gdb == nil {
		return nil
	}

	return runtime.gdb.Exit()
}

// em parelelo fica lendo o stdout do C...... TODO
func (runtime *Runtime) readOutput() {

}
