package runner

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"

	gdbmi "github.com/cyrus-and/gdb"
)

type Runner struct {
	in  io.Reader
	out io.Writer

	gdb *gdbmi.Gdb // instancia do debugger rodando
}

func New(in io.Reader, out io.Writer) *Runner {
	return &Runner{
		in:  in,
		out: out,
	}
}

// fica lendo comandos do stdin e emite eventos no stdout
func (r *Runner) Run(ctx context.Context) error {
	scanner := bufio.NewScanner(r.in)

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

		if err := r.handle(ctx, cmd); err != nil {
			return err
		}

	}

	return nil // TODO retonar erro do scan aqui?
}

// processa um comando recebido
func (r *Runner) handle(ctx context.Context, cmd Command) error {
	switch cmd.Type {
	case CommandStart:
		return r.start(cmd.BinaryPath)
	// case CommandNext:
	// case CommandStop:
	default:
		return nil
	}
}

func (r *Runner) onNotification(n map[string]interface{}) {
	// enc := json.NewEncoder(r.out)
	fmt.Println(n)
}
