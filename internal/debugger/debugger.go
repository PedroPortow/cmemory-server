package debugger

type Debugger interface {
	Start(binaryPath string) error
	Step(kind StepKind) error
	Input(text string) error
	Stop() error
	Updates() <-chan Update

	Close() error
}

// Update is one event or terminal error produced by a debugger runtime.
// A closed Updates channel means the runtime has stopped.
type Update struct {
	Event Event
	Err   error
}

// StepKind selects how the debugger advances the program. Each kind maps to a
// single gdb/MI execution command in the runtime.
type StepKind string

const (
	StepOver StepKind = "over"     // exec-next   — run current line, don't descend into calls
	StepInto StepKind = "into"     // exec-step   — descend into the called function
	StepOut  StepKind = "out"      // exec-finish — run until the current frame returns
	StepCont StepKind = "continue" // exec-continue — run until breakpoint or exit
)

type EventType string

const (
	EventStarted EventType = "started"
	EventRunning EventType = "running"
	EventPaused  EventType = "paused"
	EventExited  EventType = "exited"
	EventOutput  EventType = "output"
	EventError   EventType = "error"
)

type Event struct {
	Type EventType `json:"type"`

	Reason   string `json:"reason,omitempty"`
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	Function string `json:"function,omitempty"`
	Message  string `json:"message,omitempty"`

	ExitCode string `json:"exitCode,omitempty"` // set on EventExited
	Output   string `json:"output,omitempty"`   // set on EventOutput (target program stdout/stderr)

	Memory *MemorySnapshot `json:"memory,omitempty"`
}
