package sandbox

import (
	"context"
	"fmt"
	"maps"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/strslice"
	"github.com/docker/docker/errdefs"
)

// Sandbox is one running container.
type Sandbox struct {
	manager   *Manager
	container string
}

// Start creates and runs a new container for the given session.
func (m *Manager) Start(ctx context.Context, sessionID string) (*Sandbox, error) {
	startCtx, cancel := context.WithTimeout(ctx, m.config.StartTimeout)
	defer cancel()

	resp, err := m.client.ContainerCreate(
		startCtx,
		m.containerConfig(sessionID),
		m.hostConfig(),
		nil,
		nil,
		m.containerName(sessionID),
	)
	if err != nil {
		return nil, fmt.Errorf("create sandbox container: %w", err)
	}

	if err := m.client.ContainerStart(startCtx, resp.ID, container.StartOptions{}); err != nil {
		_ = m.client.ContainerRemove(context.Background(), resp.ID, container.RemoveOptions{Force: true})
		return nil, fmt.Errorf("start sandbox container: %w", err)
	}

	return &Sandbox{manager: m, container: resp.ID}, nil
}

func (m *Manager) hostConfig() *container.HostConfig {
	pidsLimit := m.config.PidsLimit
	hostConfig := &container.HostConfig{
		AutoRemove: true,
		CapDrop:    strslice.StrSlice{"ALL"},
		Resources: container.Resources{
			Memory:    m.config.MemoryBytes,
			NanoCPUs:  m.config.NanoCPUs,
			PidsLimit: &pidsLimit,
		},
		SecurityOpt: []string{"no-new-privileges"},
	}

	if m.config.NetworkDisabled {
		hostConfig.NetworkMode = container.NetworkMode("none")
	}

	return hostConfig
}

func (m *Manager) containerConfig(sessionID string) *container.Config {
	labels := make(map[string]string, len(m.config.Labels)+1)
	maps.Copy(labels, m.config.Labels)
	labels["session_id"] = sessionID

	return &container.Config{
		Image:      m.config.ImageName,
		Cmd:        strslice.StrSlice(m.config.IdleCommand),
		WorkingDir: m.config.WorkingDir,
		User:       m.config.User,
		Labels:     labels,
	}
}

func (s *Sandbox) Close(ctx context.Context) error {
	if err := s.manager.client.ContainerRemove(ctx, s.container, container.RemoveOptions{Force: true}); err != nil && !errdefs.IsNotFound(err) {
		return fmt.Errorf("remove sandbox container: %w", err)
	}

	return nil
}

func (s *Sandbox) ID() string {
	return s.container
}
