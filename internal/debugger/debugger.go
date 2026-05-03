package debugger

type Debugger interface {
	Start(binaryPath string) error
	Next() error
	Stop() error
	Events() <-chan Event
	Errors() <-chan error

	// stepInto, stepOut, Continue?
	Close() error
}

type EventType string

const (
	EventStarted EventType = "started"
	EventRunning EventType = "running"
	EventPaused  EventType = "paused"
	EventError   EventType = "error"
)

type Event struct {
	Type EventType `json:"type"`

	Reason   string `json:"reason,omitempty"`
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	Function string `json:"function,omitempty"`
	Message  string `json:"message,omitempty"`

	Memory *MemorySnapshot `json:"memory,omitempty"`
}
