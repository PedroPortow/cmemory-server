package sandbox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/pkg/stdcopy"
)

type ExecOptions struct {
	MaxOutputBytes int
	Stdin          []byte
	Cmd            []string
	WorkingDir     string
	Env            []string
}

type ExecResult struct {
	ExitCode int
	Stdout   string
	Stderr   string
}

func (s *Sandbox) Exec(ctx context.Context, opts ExecOptions) (*ExecResult, error) {
	resp, err := s.manager.client.ContainerExecCreate(ctx, s.container, container.ExecOptions{
		Cmd:          opts.Cmd,
		WorkingDir:   opts.WorkingDir,
		Env:          opts.Env,
		AttachStdout: true,
		AttachStdin:  true,
		AttachStderr: true,
		Tty:          false,
	})
	if err != nil {
		return nil, fmt.Errorf("create exec: %w", err)
	}

	execConn, err := s.manager.client.ContainerExecAttach(ctx, resp.ID, container.ExecAttachOptions{Tty: false})
	if err != nil {
		return nil, fmt.Errorf("attach exec: %w", err)
	}
	defer execConn.Close()

	copyDone := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			execConn.Close()
		case <-copyDone:
		}
	}()
	defer close(copyDone)

	if len(opts.Stdin) > 0 {
		if _, err := execConn.Conn.Write(opts.Stdin); err != nil {
			return nil, fmt.Errorf("write exec stdin: %w", err)
		}
	}
	if err := execConn.CloseWrite(); err != nil {
		return nil, fmt.Errorf("close exec stdin: %w", err)
	}

	limit := opts.MaxOutputBytes
	if limit <= 0 {
		limit = 64 << 10
	}
	stdout, stderr := limitedBuffer{limit: limit}, limitedBuffer{limit: 64 << 10}
	if _, err := stdcopy.StdCopy(&stdout, &stderr, execConn.Reader); err != nil && !errors.Is(err, io.EOF) {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("copy exec output: %w", err)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	inspect, err := s.manager.client.ContainerExecInspect(ctx, resp.ID)
	if err != nil {
		return nil, fmt.Errorf("inspect exec: %w", err)
	}

	return &ExecResult{
		ExitCode: inspect.ExitCode,
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
	}, nil
}

// Keep diagnostics bounded while continuing to drain Docker's output stream.
type limitedBuffer struct {
	bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	remaining := b.limit - b.Len()
	if remaining > 0 {
		_, _ = b.Buffer.Write(p[:min(n, remaining)])
	}
	return n, nil
}
