package sandbox

import (
	"errors"
	"fmt"
	"strings"

	"github.com/docker/docker/client"
)

// Manager owns the Docker client used to create sandboxes.
type Manager struct {
	client *client.Client
	config Config
}

// NewManager validates the config and opens a Docker client.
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

// TODO: remove sandboxes still running before closing the client.
func (m *Manager) Close() error {
	return m.client.Close()
}

func (m *Manager) containerName(sessionID string) string {
	sanitized := invalidContainerNameChars.ReplaceAllString(sessionID, "-")
	sanitized = strings.Trim(sanitized, "-_.")

	return fmt.Sprintf("%s-%s", m.config.ContainerPrefix, sanitized)
}
