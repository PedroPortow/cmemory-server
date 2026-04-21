package sandbox

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/strslice"
	"github.com/docker/docker/client"
)

var invalidContainerNameChars = regexp.MustCompile(`[^a-zA-Z0-9_.-]+`)

// Manager é o owner do client do docker
type Manager struct {
	client *client.Client
	config Config
}

// Sandbox is one running container.
type Sandbox struct {
	manager   *Manager
	container string
}

// NewManager validates the config and opens a Docker client
func NewManager(cfg Config) (*Manager, error) {
	if cfg.ImageName == "" {
		return nil, errors.New("sandbox img is null")
	}

	if len(cfg.IdleCommand) == 0 {
		return nil, errors.New("sandbox idle command is required")
	}

	if cfg.ContainerPrefix == "" {
		cfg.ContainerPrefix = defaultContainerPrefix
	}

	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, fmt.Errorf("create docker client: %w", err)
	}

	return &Manager{client: cli, config: cfg}, nil
}

// TODO: stop and remove any sandboxes still running before closing the client.
func (m *Manager) Close() error {
	return m.client.Close()
}

// Start creates and runs a new container for the given session.
func (m *Manager) Start(ctx context.Context, sessionID string) (*Sandbox, error) {
	startCtx, cancel := context.WithTimeout(ctx, m.config.StartTimeout) // tempo q deve levar o start
	defer cancel()

	labels := make(map[string]string, len(m.config.Labels)+1)
	maps.Copy(labels, m.config.Labels)
	labels["session_id"] = sessionID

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

	containerConfig := &container.Config{
		Image:      m.config.ImageName,
		Cmd:        strslice.StrSlice(m.config.IdleCommand),
		WorkingDir: m.config.WorkingDir,
		User:       m.config.User,
		Labels:     labels,
	}

	resp, err := m.client.ContainerCreate(startCtx, containerConfig, hostConfig, nil, nil, m.containerName(sessionID))
	if err != nil {
		return nil, fmt.Errorf("create sandbox container: %w", err)
	}

	if err := m.client.ContainerStart(startCtx, resp.ID, container.StartOptions{}); err != nil {
		_ = m.client.ContainerRemove(context.Background(), resp.ID, container.RemoveOptions{Force: true})
		return nil, fmt.Errorf("start sandbox container: %w", err)
	}

	return &Sandbox{manager: m, container: resp.ID}, nil
}

// Close stops and removes the container.
func (s *Sandbox) Close(ctx context.Context) error {
	// Docker's StopOptions.Timeout is seconds-as-*int; clamp to >=1 so a
	// sub-second config doesn't round down to 0 (which means "no timeout,
	// kill immediately").
	stopTimeout := max(int(s.manager.config.StopTimeout/time.Second), 1)

	if err := s.manager.client.ContainerStop(ctx, s.container, container.StopOptions{Timeout: &stopTimeout}); err != nil {
		return fmt.Errorf("stop sandbox container: %w", err)
	}

	if err := s.manager.client.ContainerRemove(ctx, s.container, container.RemoveOptions{Force: true}); err != nil {
		return fmt.Errorf("remove sandbox container: %w", err)
	}

	return nil
}

func (s *Sandbox) ID() string {
	return s.container
}

func (m *Manager) containerName(sessionID string) string {
	sanitized := invalidContainerNameChars.ReplaceAllString(sessionID, "-")
	sanitized = strings.Trim(sanitized, "-_.")

	return fmt.Sprintf("%s-%s", m.config.ContainerPrefix, sanitized)
}
