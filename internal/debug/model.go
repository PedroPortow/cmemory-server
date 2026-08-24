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
	HeapOriginMalloc  HeapOrigin = "malloc"
	HeapOriginCalloc  HeapOrigin = "calloc"
	HeapOriginRealloc HeapOrigin = "realloc"
)

type HeapCell struct {
	Label  string `json:"label"`
	Offset uint64 `json:"offset"`
	Type   string `json:"type,omitempty"`
	Value  string `json:"value"`
}

type HeapBlock struct {
	Address   string     `json:"address"`
	Size      uint64     `json:"size"`
	Status    HeapStatus `json:"status"`
	Origin    HeapOrigin `json:"origin,omitempty"`
	Type      string     `json:"type,omitempty"`
	Count     uint64     `json:"count,omitempty"`
	Cells     []HeapCell `json:"cells,omitempty"`
	Truncated bool       `json:"truncated,omitempty"`
}

type PointerTargetKind string

const (
	PointerTargetStack    PointerTargetKind = "stack"
	PointerTargetHeap     PointerTargetKind = "heap"
	PointerTargetGlobal   PointerTargetKind = "global"
	PointerTargetNull     PointerTargetKind = "null"
	PointerTargetDangling PointerTargetKind = "dangling"
	PointerTargetUnknown  PointerTargetKind = "unknown"
)

type PointerReference struct {
	Source        string            `json:"source"`
	SourceType    string            `json:"sourceType,omitempty"`
	SourceAddress string            `json:"sourceAddress"`
	TargetAddress string            `json:"targetAddress"`
	TargetKind    PointerTargetKind `json:"targetKind"`
	TargetLabel   string            `json:"targetLabel,omitempty"`
}

type MemoryIssueKind string

const (
	MemoryIssueLeak            MemoryIssueKind = "leak"
	MemoryIssueDanglingPointer MemoryIssueKind = "dangling_pointer"
	MemoryIssueDoubleFree      MemoryIssueKind = "double_free"
	MemoryIssueInvalidFree     MemoryIssueKind = "invalid_free"
)

type MemoryIssue struct {
	Kind    MemoryIssueKind `json:"kind"`
	Address string          `json:"address"`
	Message string          `json:"message"`
}

type Frame struct {
	Function string     `json:"function"`
	File     string     `json:"file,omitempty"`
	Line     int        `json:"line"`
	Args     []Variable `json:"args"`
	Locals   []Variable `json:"locals"`
}

type MemorySnapshot struct {
	ID        string             `json:"id"`
	Frames    []Frame            `json:"frames"`
	Globals   []Variable         `json:"globals"`
	Heap      []HeapBlock        `json:"heap"`
	Pointers  []PointerReference `json:"pointers"`
	Issues    []MemoryIssue      `json:"issues"`
	CreatedAt int64              `json:"createdAt"`
}
