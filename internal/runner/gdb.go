package runner

// ainda n sei direito qual a separacao entre gdb e runner mas enfim TODO

import (
	"fmt"

	gdbmi "github.com/cyrus-and/gdb"
)

func (r *Runner) start(binPath string) error {

	// o amigo onNotification recebe eventos assincronos do gdb
	gdb, err := gdbmi.New(r.onNotification)
	if err != nil {
		return err
	}

	r.gdb = gdb

	// go r.readOutput()

	// carrega o binário e tabela de simbolos no gdb
	if _, err := r.gdb.CheckedSend("file-exec-and-symbols", binPath); err != nil {
		fmt.Println("ERRO NO CHECKEDSEND")
		return err
	}

	// TODO: mandar msg que iniciou
	if _, err := r.gdb.CheckedSend("break-insert", "main"); err != nil {
		fmt.Println("ERRO NO CHECKEDSEND")
		return err
	}
	// TODO: mandar msg que breakpoint

	// executa e isso deve responder comn stooped ou qualer coisa ssim
	if _, err := r.gdb.CheckedSend("exec-run"); err != nil {
		fmt.Println("ERRO NO EXEC RUN")
	}

	return nil
}

// em parelelo fica lendo o stdout do C...... TODO
func (r *Runner) readOutput() {

}
