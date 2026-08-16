package compiler

import (
	"context"
	"fmt"
	"path"

	"tcc-server/internal/sandbox"
)

const (
	DefaultSourceName = "main.c"
	DefaultBinaryName = "program"

	// Precompiled into the sandbox image. Linker wrapping routes allocations
	// through the heap tracker.
	heapTrackerObject = "/opt/tracker/heap_tracker.o"
)

type Sandbox interface {
	Exec(ctx context.Context, opts sandbox.ExecOptions) (*sandbox.ExecResult, error)
	WriteFile(ctx context.Context, filePath string, data []byte, mode int64) error
}

type Compiler struct {
	sandbox Sandbox
	workdir string
}

type CompileResult struct {
	SourcePath string
	BinaryPath string
	Stdout     string
	Stderr     string
}

type CompileError struct {
	Stderr string
}

func (e *CompileError) Error() string {
	return "compile failed"
}

func New(sb Sandbox) *Compiler {
	return &Compiler{sandbox: sb, workdir: sandbox.DefaultWorkingDir}
}

func (c *Compiler) Compile(ctx context.Context, source string) (*CompileResult, error) {
	if source == "" {
		return nil, fmt.Errorf("source is required")
	}

	sourcePath := path.Join(c.workdir, DefaultSourceName)
	binaryPath := path.Join(c.workdir, DefaultBinaryName)

	cleanResult, err := c.sandbox.Exec(ctx, sandbox.ExecOptions{
		Cmd:        []string{"rm", "-f", sourcePath, binaryPath},
		WorkingDir: c.workdir,
	})
	if err != nil {
		return nil, fmt.Errorf("clean previous build: %w", err)
	}
	if cleanResult.ExitCode != 0 {
		return nil, fmt.Errorf("clean previous build: %s", cleanResult.Stderr)
	}

	if err := c.sandbox.WriteFile(ctx, sourcePath, []byte(source), sandbox.DefaultFileMode); err != nil {
		return nil, fmt.Errorf("write source: %w", err)
	}

	result, err := c.sandbox.Exec(ctx, sandbox.ExecOptions{
		Cmd: []string{
			"gcc", "-g", "-O0", "-fno-omit-frame-pointer", "-Wall", "-Wextra",
			sourcePath, heapTrackerObject,
			"-Wl,--wrap=malloc", "-Wl,--wrap=calloc", "-Wl,--wrap=realloc", "-Wl,--wrap=free",
			"-o", binaryPath,
		},
		WorkingDir: c.workdir,
	})
	if err != nil {
		return nil, fmt.Errorf("run gcc: %w", err)
	}

	compileResult := &CompileResult{
		SourcePath: sourcePath,
		BinaryPath: binaryPath,
		Stdout:     result.Stdout,
		Stderr:     result.Stderr,
	}

	if result.ExitCode != 0 {
		return compileResult, &CompileError{Stderr: result.Stderr}
	}

	return compileResult, nil
}
