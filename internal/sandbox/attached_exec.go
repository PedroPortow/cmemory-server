package sandbox

import (
	"context"
	"fmt"
	"io"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/pkg/stdcopy"
)

type AttachedExec struct {
	Stdin  io.WriteCloser
	Stdout io.ReadCloser
	Stderr io.ReadCloser

	close func()
}

func (e *AttachedExec) Close() error {
	if e == nil || e.close == nil {
		return nil
	}

	e.close()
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

	go func() {
		// fica copiando a saida do docker
		_, copyErr := stdcopy.StdCopy(stdoutWriter, stderrWriter, hijacked.Reader)
		_ = stdoutWriter.CloseWithError(copyErr)
		_ = stderrWriter.CloseWithError(copyErr)

		hijacked.Close()
	}()

	return &AttachedExec{
		Stdin:  &attachStdin{resp: &hijacked}, // escreve na conexao do docker
		Stdout: stdoutReader,
		Stderr: stderrReader,
		close:  hijacked.Close,
	}, nil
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
