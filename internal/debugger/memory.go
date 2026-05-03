package debugger

// representa uma variavel observada pelo debugger (loc, arg ou global)
type Variable struct {
	Name    string `json:"name"`
	Type    string `json:"type,omitempty"`
	Value   string `json:"value,omitempty"`
	Address string `json:"address,omitempty"`
	// TODO: quanto de memoria ocupa?
}

type MemorySnapshot struct {
	ID        string     `json:"id"`
	Locals    []Variable `json:"locals,omitempty"`
	Globals   []Variable `json:"globals,omitempty"`
	CreatedAt int64      `json:"createdAt"`
}
