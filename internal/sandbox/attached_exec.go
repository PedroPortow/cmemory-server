package sandbox

import (
	"context"
	"fmt"
	"io"
	"sync"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/pkg/stdcopy"
)

type AttachedExec struct {
	Stdin  io.WriteCloser
	Stdout io.ReadCloser
	Stderr io.ReadCloser

	close func()
	done  chan struct{}
	once  sync.Once
}

func (e *AttachedExec) Close() error {
	if e == nil {
		return nil
	}

	e.once.Do(func() {
		if e.close != nil {
			e.close()
		}
		if e.Stdout != nil {
			_ = e.Stdout.Close()
		}
		if e.Stderr != nil {
			_ = e.Stderr.Close()
		}
		if e.Stdin != nil {
			_ = e.Stdin.Close()
		}
		if e.done != nil {
			<-e.done
		}
	})
	return nil
}

func (s *Sandbox) StartAttachedExec(ctx context.Context, opts ExecOptions) (*AttachedExec, error) {
	resp, err := s.manager.client.ContainerExecCreate(ctx, s.container, container.ExecOptions{
		Cmd:          opts.Cmd,
		WorkingDir:   opts.WorkingDir,
		Env:          opts.Env,
		AttachStdin:  true,
		AttachStdout: true,
		AttachStderr: true,
		Tty:          false, // stdout e stderr separados
	})
	if err != nil {
		return nil, fmt.Errorf("create attached exec: %w", err)
	}

	hijacked, err := s.manager.client.ContainerExecAttach(ctx, resp.ID, container.ExecAttachOptions{Tty: false})
	if err != nil {
		return nil, fmt.Errorf("attach exec: %w", err)
	}

	stdoutReader, stdoutWriter := io.Pipe()
	stderrReader, stderrWriter := io.Pipe()
	done := make(chan struct{})

	go func() {
		defer close(done)
		_, copyErr := stdcopy.StdCopy(stdoutWriter, stderrWriter, hijacked.Reader)
		_ = stdoutWriter.CloseWithError(copyErr)
		_ = stderrWriter.CloseWithError(copyErr)

		hijacked.Close()
	}()

	exec := &AttachedExec{
		Stdin:  &attachStdin{resp: &hijacked},
		Stdout: stdoutReader,
		Stderr: stderrReader,
		close:  hijacked.Close,
		done:   done,
	}
	exec.closeOnCancel(ctx)
	return exec, nil
}

func (e *AttachedExec) closeOnCancel(ctx context.Context) {
	go func() {
		select {
		case <-ctx.Done():
			_ = e.Close()
		case <-e.done:
		}
	}()
}

type attachStdin struct {
	resp *types.HijackedResponse
}

func (w *attachStdin) Write(p []byte) (int, error) {
	return w.resp.Conn.Write(p)
}

func (w *attachStdin) Close() error {
	return w.resp.CloseWrite()
}
