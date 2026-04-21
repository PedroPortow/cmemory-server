package sandbox

import (
	"os"
	"time"
)

const (
	defaultImageName       = "alpine:3.20"
	defaultContainerPrefix = "gdb-sandbox"
)

type Config struct {
	ImageName       string
	ContainerPrefix string
	IdleCommand     []string
	WorkingDir      string
	User            string
	MemoryBytes     int64
	NanoCPUs        int64
	PidsLimit       int64
	StartTimeout    time.Duration
	StopTimeout     time.Duration
	NetworkDisabled bool
	Labels          map[string]string
}

func DefaultConfig() Config {
	return Config{
		ImageName:       defaultImageName,
		ContainerPrefix: defaultContainerPrefix,
		IdleCommand:     []string{"sleep", "infinity"},
		MemoryBytes:     1 << 30,
		NanoCPUs:        1_000_000_000,
		PidsLimit:       128,
		StartTimeout:    10 * time.Second,
		StopTimeout:     5 * time.Second,
		NetworkDisabled: true,
		Labels: map[string]string{
			"app":       "gdb-sandbox",
			"component": "sandbox",
		},
	}
}

func ConfigFromEnv() Config {
	cfg := DefaultConfig()

	if imageName := os.Getenv("SANDBOX_IMAGE"); imageName != "" {
		cfg.ImageName = imageName
	}

	if user := os.Getenv("SANDBOX_USER"); user != "" {
		cfg.User = user
	}

	if workingDir := os.Getenv("SANDBOX_WORKDIR"); workingDir != "" {
		cfg.WorkingDir = workingDir
	}

	return cfg
}
