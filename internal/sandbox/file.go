package sandbox

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"

	"github.com/docker/docker/api/types/container"
)

// DefaultFileMode lets the owner write and everyone read.
const DefaultFileMode int64 = 0644

// WriteFile writes a file to the sandbox container.
func (s *Sandbox) WriteFile(ctx context.Context, filePath string, data []byte, mode int64) error {
	if filePath == "" {
		return errors.New("file path is required")
	}
	if mode == 0 {
		mode = DefaultFileMode
	}

	dir := path.Dir(filePath)
	name := path.Base(filePath)
	if dir == "." || dir == "/" || name == "." || name == "/" {
		return fmt.Errorf("invalid file path %q", filePath)
	}

	archive, err := newFileTarReader(name, data, mode)
	if err != nil {
		return err
	}

	if err := s.manager.client.CopyToContainer(ctx, s.container, dir, archive, container.CopyToContainerOptions{}); err != nil {
		return fmt.Errorf("copy file to container: %w", err)
	}

	return nil
}

func newFileTarReader(name string, data []byte, mode int64) (*bytes.Reader, error) {
	var archive bytes.Buffer
	tw := tar.NewWriter(&archive)

	if err := tw.WriteHeader(&tar.Header{
		Name: name,
		Mode: mode,
		Size: int64(len(data)),
	}); err != nil {
		return nil, fmt.Errorf("write tar header: %w", err)
	}

	if _, err := tw.Write(data); err != nil {
		return nil, fmt.Errorf("write tar content: %w", err)
	}

	if err := tw.Close(); err != nil {
		return nil, fmt.Errorf("close tar writer: %w", err)
	}

	return bytes.NewReader(archive.Bytes()), nil
}
