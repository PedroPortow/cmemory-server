package debug

type Debugger interface {
	Step(kind StepKind) error
	Input(text string) error
	Updates() <-chan Update
	Close() error
}

// closed Updates channel signficia que runtime stopped.
type Update struct {
	Event Event
	Err   error
}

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

// variavel é local, arg ou global
type Variable struct {
	Name    string     `json:"name"`
	Type    string     `json:"type,omitempty"`
	Value   string     `json:"value,omitempty"`
	Address string     `json:"address,omitempty"`
	Size    uint64     `json:"size,omitempty"`
	Fields  []Variable `json:"fields,omitempty"`
}

type HeapStatus string

const (
	HeapStatusAllocated HeapStatus = "allocated"
	HeapStatusFreed     HeapStatus = "freed"
)

type HeapOrigin string

const (
	HeapOriginMalloc HeapOrigin = "malloc"
	HeapOriginCalloc HeapOrigin = "calloc"
)

type HeapBlock struct {
	ID      string     `json:"id"`
	Address string     `json:"address"`
	Size    uint64     `json:"size"`
	Status  HeapStatus `json:"status"`
	Origin  HeapOrigin `json:"origin,omitempty"`
	Content *Variable  `json:"content,omitempty"`
}

type Frame struct {
	Function string     `json:"function"`
	File     string     `json:"file,omitempty"`
	Line     int        `json:"line"`
	Args     []Variable `json:"args"`
	Locals   []Variable `json:"locals"`
}

type MemorySnapshot struct {
	ID        string      `json:"id"`
	Frames    []Frame     `json:"frames"`
	Globals   []Variable  `json:"globals"`
	Heap      []HeapBlock `json:"heap"`
	CreatedAt int64       `json:"createdAt"`
}
