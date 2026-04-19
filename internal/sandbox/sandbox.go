package sandbox

type Config struct {
	ImageName       string
	MemoryLimit     string
	CPUQuota        string
	Timeout         string // tempo de vida max pro container
	NetworkDisabled bool
}
