package sandbox

import (
	"context"
	"fmt"
	"strconv"
)

func (s *Sandbox) WriteFile(ctx context.Context, filePath string, data []byte) error {
	result, err := s.Exec(ctx, ExecOptions{
		Cmd:   []string{"sh", "-c", "cat > \"$1\"", "sh", filePath},
		Stdin: data,
	})
	if err != nil {
		return err
	}
	if result.ExitCode != 0 {
		return fmt.Errorf("write container file: %s", result.Stderr)
	}
	return nil
}

func (s *Sandbox) ReadFile(ctx context.Context, filePath string, maxBytes int) ([]byte, error) {
	result, err := s.Exec(ctx, ExecOptions{
		Cmd:            []string{"head", "-c", strconv.Itoa(maxBytes + 1), "--", filePath},
		MaxOutputBytes: maxBytes + 1,
	})

	if err != nil {
		return nil, err
	}

	if result.ExitCode != 0 {
		return nil, fmt.Errorf("read container file: %s", result.Stderr)
	}

	if len(result.Stdout) > maxBytes {
		return nil, fmt.Errorf("container file exceeds %d bytes", maxBytes)
	}

	return []byte(result.Stdout), nil
}
