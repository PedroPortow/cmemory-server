package api

import (
	"time"
)

const (
	defaultMaxSessions        = 8
	defaultMaxMessageBytes    = 1 << 20
	defaultMaxSessionDuration = 30 * time.Minute
	defaultIdleTimeout        = 5 * time.Minute
)

type Config struct {
	AllowedOrigins     []string
	MaxSessions        int
	MaxMessageBytes    int64
	MaxSessionDuration time.Duration
	IdleTimeout        time.Duration
}

func DefaultConfig() Config {
	return Config{
		AllowedOrigins:     []string{"localhost:5173", "127.0.0.1:5173"},
		MaxSessions:        defaultMaxSessions,
		MaxMessageBytes:    defaultMaxMessageBytes,
		MaxSessionDuration: defaultMaxSessionDuration,
		IdleTimeout:        defaultIdleTimeout,
	}
}
