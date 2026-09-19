package execution

type Request struct {
	Source string `json:"source"`
	Stdin  string `json:"stdin"`
}

type Status string

const (
	Finished     Status = "finished"
	CompileError Status = "compile_error"
	RuntimeError Status = "runtime_error"
	Limit        Status = "limit"
)

type Trace struct {
	Status      Status `json:"status"`
	Diagnostics string `json:"diagnostics"`
	Steps       []Step `json:"steps"`
	ExitCode    *int   `json:"exitCode,omitempty"`
}

type Step struct {
	Memory   *MemorySnapshot `json:"memory"`
	Output   string          `json:"output"`
	Terminal bool            `json:"terminal"`
}

type VariableKind string

const (
	VariableKindStruct  VariableKind = "struct"
	VariableKindArray   VariableKind = "array"
	VariableKindPointer VariableKind = "pointer"
	VariableKindScalar  VariableKind = "scalar"
	VariableKindOther   VariableKind = "other"
)

// variavel é local, arg ou global
type Variable struct {
	Name    string       `json:"name"`
	Type    string       `json:"type,omitempty"`
	Kind    VariableKind `json:"kind"`
	Value   string       `json:"value,omitempty"`
	Address string       `json:"address,omitempty"`
	Size    uint64       `json:"size,omitempty"`
	Fields  []Variable   `json:"fields,omitempty"`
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
