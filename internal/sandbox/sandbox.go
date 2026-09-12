package sandbox

import (
	"context"
	"fmt"
	"maps"
	"sync"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/strslice"
	"github.com/docker/docker/errdefs"
)

// Sandbox is one running container.
type Sandbox struct {
	manager   *Manager
	container string
	closeMu   sync.Mutex
	closed    bool
}

// Start creates and runs a new container for the given session.
func (manager *Manager) Start(ctx context.Context, sessionID string) (*Sandbox, error) {
	startCtx, cancel := context.WithTimeout(ctx, manager.config.StartTimeout)
	defer cancel()

	resp, err := manager.client.ContainerCreate(
		startCtx,
		manager.containerConfig(sessionID),
		manager.hostConfig(),
		nil,
		nil,
		manager.containerName(sessionID),
	)
	if err != nil {
		return nil, fmt.Errorf("create sandbox container: %w", err)
	}

	if err := manager.client.ContainerStart(startCtx, resp.ID, container.StartOptions{}); err != nil {
		_ = manager.client.ContainerRemove(context.Background(), resp.ID, container.RemoveOptions{Force: true})
		return nil, fmt.Errorf("start sandbox container: %w", err)
	}

	manager.track(resp.ID) // add sanbox to the manager's list of sandboxes
	return &Sandbox{manager: manager, container: resp.ID}, nil
}

func (manager *Manager) hostConfig() *container.HostConfig {
	pidsLimit := manager.config.PidsLimit
	hostConfig := &container.HostConfig{
		AutoRemove:     true,
		CapDrop:        strslice.StrSlice{"ALL"},
		ReadonlyRootfs: true,
		Tmpfs: map[string]string{
			manager.config.WorkingDir: "rw,exec,nosuid,size=64m,mode=1777",
			"/tmp":                    "rw,noexec,nosuid,size=8m,mode=1777",
		},
		Resources: container.Resources{
			Memory:    manager.config.MemoryBytes,
			NanoCPUs:  manager.config.NanoCPUs,
			PidsLimit: &pidsLimit,
		},
		SecurityOpt: []string{"no-new-privileges"},
	}

	if manager.config.NetworkDisabled {
		hostConfig.NetworkMode = container.NetworkMode("none")
	}

	return hostConfig
}

func (manager *Manager) containerConfig(sessionID string) *container.Config {
	labels := make(map[string]string, len(manager.config.Labels)+1)
	maps.Copy(labels, manager.config.Labels)
	labels["session_id"] = sessionID

	return &container.Config{
		Image:      manager.config.ImageName,
		Cmd:        strslice.StrSlice(manager.config.IdleCommand),
		WorkingDir: manager.config.WorkingDir,
		User:       manager.config.User,
		Labels:     labels,
	}
}

func (s *Sandbox) Close(ctx context.Context) error {
	s.closeMu.Lock()
	defer s.closeMu.Unlock()
	if s.closed {
		return nil
	}

	if err := s.manager.remove(ctx, s.container); err != nil {
		return err
	}
	s.closed = true
	return nil
}

func (manager *Manager) remove(ctx context.Context, containerID string) error {
	if err := manager.client.ContainerRemove(ctx, containerID, container.RemoveOptions{Force: true}); err != nil && !errdefs.IsNotFound(err) {
		return fmt.Errorf("remove sandbox container %s: %w", containerID, err)
	}
	manager.untrack(containerID)
	return nil
}

func (s *Sandbox) ID() string {
	return s.container
}

func (s *Sandbox) WorkingDir() string {
	return s.manager.config.WorkingDir
}
