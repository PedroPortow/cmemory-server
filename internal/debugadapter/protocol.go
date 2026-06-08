package debugadapter

// esse protocol n deve ser especifico pro gdb

import "tcc-server/internal/debugger"

type CommandType string

const (
	CommandStart CommandType = "start"
	CommandStep  CommandType = "step"
	CommandInput CommandType = "input"
	CommandStop  CommandType = "stop"
)

type Command struct {
	Type       CommandType       `json:"type"`
	BinaryPath string            `json:"binaryPath,omitempty"`
	Kind       debugger.StepKind `json:"kind,omitempty"` // set on CommandStep
	Text       string            `json:"text,omitempty"` // set on CommandInput (stdin for target program)
}
