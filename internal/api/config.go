package api

type Config struct {
	AllowedOrigins []string
	MaxConcurrent  int
}

func DefaultConfig() Config {
	return Config{
		AllowedOrigins: []string{"http://localhost:5173", "http://127.0.0.1:5173"},
		MaxConcurrent:  8,
	}
}
