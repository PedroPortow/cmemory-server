package debugadapter

// esse protocol n deve ser especifico pro gdb

type CommandType string

const (
	CommandStart CommandType = "start"
	CommandNext  CommandType = "next"
	CommandStop  CommandType = "stop"
)

type Command struct {
	Type       CommandType `json:"type"`
	BinaryPath string      `json:"binaryPath,omitempty"`
	Text       string      `json:"text,omitempty"`
}
