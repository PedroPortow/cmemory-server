package execution

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"path"
	"time"

	"tcc-server/internal/compiler"
	"tcc-server/internal/sandbox"
)

const (
	MaxTraceBytes = 16 << 20
	RunTimeout    = 35 * time.Second
)

type Runner struct {
	manager *sandbox.Manager
}

func NewRunner(manager *sandbox.Manager) *Runner {
	return &Runner{manager: manager}
}

func (runner *Runner) Run(ctx context.Context, request Request) (*Trace, error) {
	ctx, cancel := context.WithTimeout(ctx, RunTimeout)
	defer cancel()

	sb, err := runner.manager.Start(ctx, rand.Text())
	if err != nil {
		return nil, err
	}

	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if err := sb.Close(cleanup); err != nil {
			log.Printf("remove execution sandbox: %v", err)
		}
	}()

	compileCtx, cancelCompile := context.WithTimeout(ctx, 8*time.Second)
	compiled, err := compiler.New(sb).Compile(compileCtx, request.Source)
	cancelCompile()
	if err != nil {
		var compileErr *compiler.CompileError
		if errors.As(err, &compileErr) {
			return &Trace{Status: CompileError, Diagnostics: compileErr.Stderr, Steps: []Step{}}, nil
		}
		return nil, err
	}
	if err := sb.WriteFile(ctx, path.Join(sb.WorkingDir(), "stdin"), []byte(request.Stdin)); err != nil {
		return nil, err
	}

	result, err := sb.Exec(ctx, sandbox.ExecOptions{
		Cmd: []string{
			"timeout", "--signal=KILL", "15s",
			"gdb", "--quiet", "-nx", "--batch", "-iex", "set auto-load off",
			"-x", "/opt/gdb-memory-snapshot/trace.py", "--args", compiled.BinaryPath,
		},
		WorkingDir: sb.WorkingDir(),
	})
	if err != nil {
		return nil, err
	}

	raw, err := sb.ReadFile(ctx, path.Join(sb.WorkingDir(), "trace.json"), MaxTraceBytes)
	if err != nil {
		return nil, fmt.Errorf("read execution trace (gdb exit %d): %w; %s", result.ExitCode, err, result.Stderr)
	}

	var trace Trace
	if err := json.Unmarshal(raw, &trace); err != nil {
		return nil, fmt.Errorf("decode execution trace: %w", err)
	}

	if trace.Steps == nil || len(trace.Steps) > 400 || (trace.Status != Finished && trace.Status != RuntimeError && trace.Status != Limit) {
		return nil, errors.New("invalid execution trace")
	}

	if result.ExitCode == 124 || result.ExitCode == 137 {
		trace.Status = Limit
		trace.Diagnostics = "Limite de tempo atingido"
	} else if result.ExitCode != 0 {
		trace.Status = RuntimeError
		trace.Diagnostics = "A captura foi interrompida pelo depurador.\n" + result.Stderr
	}

	trace.Diagnostics = compiled.Stderr + trace.Diagnostics

	return &trace, nil
}
