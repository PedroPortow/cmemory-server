package sandbox

import (
	"time"
)

const (
	defaultSandboxImg      = "tcc-sandbox:dev"
	defaultContainerPrefix = "gdb-sandbox"
	DefaultWorkingDir      = "/workspace"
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
	NetworkDisabled bool
	Labels          map[string]string
}

func DefaultConfig() Config {
	return Config{
		ImageName:       defaultSandboxImg,
		ContainerPrefix: defaultContainerPrefix,
		IdleCommand:     []string{"sleep", "infinity"},
		WorkingDir:      DefaultWorkingDir,
		MemoryBytes:     256 << 20,   // 256MB // validar esasas coisas aqui...
		NanoCPUs:        500_000_000, // 0.5 CPU
		PidsLimit:       64,
		StartTimeout:    10 * time.Second,
		NetworkDisabled: true,
		Labels: map[string]string{
			"app":       "gdb-sandbox",
			"component": "sandbox",
		},
	}
}
