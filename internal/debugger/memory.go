package debugger

// representa uma variavel observada pelo debugger (loc, arg ou global)
type Variable struct {
	Name    string `json:"name"`
	Type    string `json:"type,omitempty"`
	Value   string `json:"value,omitempty"`
	Address string `json:"address,omitempty"`
	// TODO: quanto de memoria ocupa?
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
	Status  HeapStatus `json:"status"` // allocated ou freed? TODO
}

type HeapDiagnostics struct {
	// invalid free, double free?? TODO
}

// TODO: talvez pensar em uma estrutura de references pra resolver os ponteiros no client?

// um frame da call stack. Args separado de Locals pro client montar a assinatura.
type Frame struct {
	Function string     `json:"function"`
	File     string     `json:"file,omitempty"`
	Line     int        `json:"line"`
	Args     []Variable `json:"args,omitempty"`
	Locals   []Variable `json:"locals,omitempty"`
}

type MemorySnapshot struct {
	ID        string      `json:"id"`
	Frames    []Frame     `json:"frames,omitempty"` // index 0 = frame ativo (mais interno)
	Globals   []Variable  `json:"globals,omitempty"`
	Heap      []HeapBlock `json:"heap"`
	CreatedAt int64       `json:"createdAt"`
}
