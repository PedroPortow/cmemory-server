package sandbox

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"github.com/docker/docker/client"
)

// Manager owns the Docker client used to create sandboxes.
type Manager struct {
	client *client.Client
	config Config

	mu        sync.Mutex
	sandboxes map[string]struct{}
}

var invalidContainerNameChars = regexp.MustCompile(`[^a-zA-Z0-9_.-]+`)

// NewManager validates the config and opens a Docker client.
func NewManager(cfg Config) (*Manager, error) {
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, fmt.Errorf("create docker client: %w", err)
	}

	return &Manager{
		client:    cli,
		config:    cfg,
		sandboxes: make(map[string]struct{}),
	}, nil
}

// Close removes any sandboxes that survived their sessions, then closes Docker.
func (m *Manager) Close(ctx context.Context) error {
	m.mu.Lock()
	containers := make([]string, 0, len(m.sandboxes))
	for containerID := range m.sandboxes {
		containers = append(containers, containerID)
	}
	m.mu.Unlock()

	var errs []error
	for _, containerID := range containers {
		if err := m.remove(ctx, containerID); err != nil {
			errs = append(errs, err)
		}
	}
	if err := m.client.Close(); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func (m *Manager) track(containerID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sandboxes[containerID] = struct{}{}
}

func (m *Manager) untrack(containerID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sandboxes, containerID)
}

func (m *Manager) containerName(sessionID string) string {
	sanitized := invalidContainerNameChars.ReplaceAllString(sessionID, "-")
	sanitized = strings.Trim(sanitized, "-_.")

	return fmt.Sprintf("%s-%s", m.config.ContainerPrefix, sanitized)
}
