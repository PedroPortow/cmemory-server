package debugger

// representa uma variavel observada pelo debugger (loc, arg ou global)
type Variable struct {
	Name    string `json:"name"`
	Type    string `json:"type,omitempty"`
	Value   string `json:"value,omitempty"`
	Address string `json:"address,omitempty"`
	Size    uint64 `json:"-"`
}

type HeapStatus string

const (
	HeapStatusAllocated HeapStatus = "allocated"
	HeapStatusFreed     HeapStatus = "freed"
)

// bloco alocado com malloc (por nequanto, deopis calloc/realloc e td mais), capturado pelo heap tracker (--wrap=malloc)
type HeapBlock struct {
	Address string     `json:"address"`
	Size    uint64     `json:"size"`
	Status  HeapStatus `json:"status"`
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

// um frame da call stack. Args separado de Locals pro client montar a assinatura.
type Frame struct {
	Function string     `json:"function"`
	File     string     `json:"file,omitempty"`
	Line     int        `json:"line"`
	Args     []Variable `json:"args"`
	Locals   []Variable `json:"locals"`
}

type MemorySnapshot struct {
	ID        string             `json:"id"`
	Frames    []Frame            `json:"frames"` // index 0 = frame ativo (mais interno)
	Globals   []Variable         `json:"globals"`
	Heap      []HeapBlock        `json:"heap"`
	Pointers  []PointerReference `json:"pointers"`
	Issues    []MemoryIssue      `json:"issues"`
	CreatedAt int64              `json:"createdAt"`
}
