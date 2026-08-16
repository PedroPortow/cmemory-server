package debugadapter

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"tcc-server/internal/debugger"
)

// snapshot da call stack inteira. currentFile (vindo do frame parado)
// filtra os globais pra nao puxar simbolos merdas
func (runtime *Runtime) snapshot(currentFile, threadID string, final bool) (*debugger.MemorySnapshot, error) {
	frames, err := runtime.listFrames(threadID)
	if err != nil {
		return nil, fmt.Errorf("list frames: %w", err)
	}
	if final && len(frames) == 0 && runtime.lastSnapshot != nil {
		frames = runtime.lastSnapshot.Frames
	}

	globals, err := runtime.listGlobals(currentFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "list globals: %v\n", err)
		globals = []debugger.Variable{}
	}
	if final && len(globals) == 0 && runtime.lastSnapshot != nil {
		globals = runtime.lastSnapshot.Globals
	}

	heap, err := runtime.evaluateHeap()
	if err != nil {
		return nil, fmt.Errorf("list heap: %w", err)
	}

	issues, err := runtime.evaluateHeapIssues()
	if err != nil {
		return nil, fmt.Errorf("list heap issues: %w", err)
	}
	pointers, issues := analyzeMemory(frames, globals, heap, issues, final)

	seq := runtime.snapshotSeq.Add(1)
	return &debugger.MemorySnapshot{
		ID:        fmt.Sprintf("snap-%d", seq),
		Frames:    nonNil(frames),
		Globals:   nonNil(globals),
		Heap:      nonNil(heap),
		Pointers:  pointers,
		Issues:    issues,
		CreatedAt: time.Now().UnixMilli(),
	}, nil
}

// le os blocos gravados pelo heap tracker (tracker/heap_tracker.c, linkado via --wrap=malloc).
// __heap_count/__heap_records sao globais do binario, entao da pra ler tudo com data-evaluate-expression.
func (runtime *Runtime) evaluateHeap() ([]debugger.HeapBlock, error) {

	rawCount, err := runtime.evaluate("__heap_count")
	if err != nil {
		return nil, fmt.Errorf("evaluate __heap_count: %w", err)
	}

	count, err := parseGDBUint(rawCount)
	if err != nil {
		return nil, fmt.Errorf("parse __heap_count %q: %w", rawCount, err)
	}

	blocks := make([]debugger.HeapBlock, 0, count)
	for i := uint64(0); i < count; i++ {
		addr, err := runtime.evaluate(fmt.Sprintf("__heap_records[%d].ptr", i))
		if err != nil {
			return blocks, fmt.Errorf("evaluate record %d ptr: %w", i, err)
		}
		rawSize, err := runtime.evaluate(fmt.Sprintf("__heap_records[%d].size", i))
		if err != nil {
			return blocks, fmt.Errorf("evaluate record %d size: %w", i, err)
		}
		size, err := parseGDBUint(rawSize)
		if err != nil {
			return blocks, fmt.Errorf("parse record %d size %q: %w", i, rawSize, err)
		}

		rawStatus, err := runtime.evaluate(fmt.Sprintf("__heap_records[%d].status", i))
		if err != nil {
			return blocks, fmt.Errorf("evaluate record %d status: %w", i, err)
		}
		statusValue, err := parseGDBUint(rawStatus)
		if err != nil {
			return blocks, fmt.Errorf("parse record %d status %q: %w", i, rawStatus, err)
		}
		status := debugger.HeapStatusAllocated
		switch statusValue {
		case 1:
		case 2:
			status = debugger.HeapStatusFreed
		default:
			return blocks, fmt.Errorf("record %d has unknown status %d", i, statusValue)
		}
		blocks = append(blocks, debugger.HeapBlock{Address: canonicalAddress(addr), Size: size, Status: status})
	}

	return blocks, nil
}

func (runtime *Runtime) evaluateHeapIssues() ([]debugger.MemoryIssue, error) {
	rawCount, err := runtime.evaluate("__heap_issue_count")
	if err != nil {
		return nil, err
	}
	count, err := parseGDBUint(rawCount)
	if err != nil {
		return nil, fmt.Errorf("parse __heap_issue_count %q: %w", rawCount, err)
	}

	issues := make([]debugger.MemoryIssue, 0, count)
	for i := uint64(0); i < count; i++ {
		address, err := runtime.evaluate(fmt.Sprintf("__heap_issues[%d].ptr", i))
		if err != nil {
			return issues, err
		}
		rawKind, err := runtime.evaluate(fmt.Sprintf("__heap_issues[%d].kind", i))
		if err != nil {
			return issues, err
		}
		kind, err := parseGDBUint(rawKind)
		if err != nil {
			return issues, err
		}
		address = canonicalAddress(address)
		issue := debugger.MemoryIssue{Address: address}
		switch kind {
		case 1:
			issue.Kind = debugger.MemoryIssueDoubleFree
			issue.Message = "address released more than once: " + address
		case 2:
			issue.Kind = debugger.MemoryIssueInvalidFree
			issue.Message = "attempted to release untracked address " + address
		default:
			return issues, fmt.Errorf("heap issue %d has unknown kind %d", i, kind)
		}
		issues = append(issues, issue)
	}
	return issues, nil
}

// -stack-list-frames ->
//
//	^done,stack=[frame={level="0",func="add",file="io_demo.c",line="6",...}, ...]
//
// depois, por frame, -stack-list-variables --thread N --frame M --simple-values,
// que traz args (arg="1") e locals juntos. Usando --thread/--frame nao precisa
// de -stack-select-frame, entao heap/globals continuam avaliando no frame 0.
//
// --simple-values inclui type+value pra var normais
// structs/arrays vem so com name (precisaria -data-evaluate-expression pra expandiR)
func (runtime *Runtime) listFrames(threadID string) ([]debugger.Frame, error) {
	result, err := runtime.gdb.CheckedSend("stack-list-frames")
	if err != nil {
		return nil, err
	}

	payload, _ := result["payload"].(map[string]any)
	items, _ := payload["stack"].([]any)

	frames := make([]debugger.Frame, 0, len(items))
	for _, item := range items {
		entry, ok := item.(map[string]any)
		if !ok {
			continue
		}
		// a lib pode entregar {frame:{...}} ou o mapa do frame direto
		if inner, ok := entry["frame"].(map[string]any); ok {
			entry = inner
		}

		file, _ := entry["file"].(string)
		fullname, _ := entry["fullname"].(string)
		// sem file = sem debug info (__libc_start_main/_start); tracker tambem fica de fora
		if file == "" || file == trackerSource || fullname == trackerSource {
			continue
		}

		function, _ := entry["func"].(string)
		level, _ := entry["level"].(string)
		line, err := gdbLine(entry["line"])
		if err != nil {
			return nil, err
		}

		frame := debugger.Frame{
			Function: function,
			File:     file,
			Line:     line,
			Args:     []debugger.Variable{},
			Locals:   []debugger.Variable{},
		}

		args, locals, err := runtime.listFrameVariables(threadID, level)
		if err != nil {
			// um frame ruim nao mata o snapshot inteiro
			fmt.Fprintf(os.Stderr, "[listFrames] frame %s vars: %v\n", level, err)
		} else {
			frame.Args = args
			frame.Locals = locals
		}

		frames = append(frames, frame)
	}

	return frames, nil
}

func (runtime *Runtime) listFrameVariables(threadID, level string) (args, locals []debugger.Variable, err error) {
	result, err := runtime.gdb.CheckedSend("stack-list-variables",
		"--thread", threadID, "--frame", level, "--simple-values")
	if err != nil {
		return nil, nil, err
	}

	payload, _ := result["payload"].(map[string]any)
	items, _ := payload["variables"].([]any)

	for _, item := range items {
		entry, ok := item.(map[string]any)
		if !ok {
			continue
		}
		name, _ := entry["name"].(string)
		typ, _ := entry["type"].(string)
		value, _ := entry["value"].(string)

		v := runtime.locateVariable(threadID, level, debugger.Variable{Name: name, Type: typ, Value: value})

		if isArg, _ := entry["arg"].(string); isArg == "1" {
			args = append(args, v)
			continue
		}

		locals = append(locals, v)
	}

	return nonNil(args), nonNil(locals), nil
}

func (runtime *Runtime) locateVariable(threadID, level string, variable debugger.Variable) debugger.Variable {
	// --simple-values omite value de array/struct/union; busca sob demanda.
	// ponytail: um round-trip extra so pros agregados. --all-values traria tudo
	// de uma vez, mas um simbolo ruim derruba o frame inteiro.
	if variable.Value == "" {
		variable.Value, _ = runtime.evaluateInFrame(threadID, level, variable.Name)
	}
	variable.Address, _ = runtime.evaluateInFrame(threadID, level, "(void*)&"+variable.Name)
	variable.Address = canonicalAddress(variable.Address)
	if rawSize, err := runtime.evaluateInFrame(threadID, level, "sizeof("+variable.Name+")"); err == nil {
		variable.Size, _ = parseGDBUint(rawSize)
	}
	return variable
}

// usa -symbol-info-variables, que retorna simbolos agrupados por arquivo.
//
// filtrando pelo arquivo do frame atual, assim ja fica pronto pra suportar multiplos arquivos
// futuramente. (TODO)
//
//	symbols={debug=[{filename="...", fullname="...",
//	                 symbols=[{line="N",name="g",type="int", ...}, ...]}, ...]}
func (runtime *Runtime) listGlobals(currentFile string) ([]debugger.Variable, error) {
	result, err := runtime.gdb.CheckedSend("symbol-info-variables")

	if err != nil {
		return nil, err
	}
	payload, _ := result["payload"].(map[string]any)
	symbols, _ := payload["symbols"].(map[string]any)
	debug, _ := symbols["debug"].([]any)

	vars := make([]debugger.Variable, 0)
	for _, fileEntry := range debug {
		file, ok := fileEntry.(map[string]any)
		if !ok {
			continue
		}
		filename, _ := file["filename"].(string)
		fullname, _ := file["fullname"].(string)

		// frame.file pode vir como basename ou fullname dependendo do build.
		if currentFile != "" && filename != currentFile && fullname != currentFile {
			continue
		}

		entries, _ := file["symbols"].([]any)
		for _, item := range entries {
			sym, ok := item.(map[string]any)
			if !ok {
				continue
			}
			name, _ := sym["name"].(string)
			typ, _ := sym["type"].(string)

			value, _ := runtime.evaluate(name)
			addr, _ := runtime.evaluate("(void*)&" + name)
			rawSize, _ := runtime.evaluate("sizeof(" + name + ")")
			size, _ := parseGDBUint(rawSize)

			vars = append(vars, debugger.Variable{
				Name:    name,
				Type:    typ,
				Value:   value,
				Address: canonicalAddress(addr),
				Size:    size,
			})
		}
	}

	return vars, nil
}

// evaluate roda -data-evaluate-expression e devolve so o value.
// Erros viram string vazia -- caller decide se isso e fatal.
func (runtime *Runtime) evaluate(expr string) (string, error) {
	return runtime.evaluateWith(nil, expr)
}

// evaluateInFrame avalia no contexto de um frame especifico (--thread/--frame).
func (runtime *Runtime) evaluateInFrame(threadID, level, expr string) (string, error) {
	return runtime.evaluateWith([]string{"--thread", threadID, "--frame", level}, expr)
}

func (runtime *Runtime) evaluateWith(opts []string, expr string) (string, error) {
	result, err := runtime.gdb.CheckedSend("data-evaluate-expression",
		append(opts, evaluateExpressionArgument(expr))...)
	if err != nil {
		return "", err
	}
	payload, _ := result["payload"].(map[string]any)
	value, _ := payload["value"].(string)
	return value, nil
}

func evaluateExpressionArgument(expr string) string {
	return expr
}

func parseGDBUint(value string) (uint64, error) {
	return strconv.ParseUint(strings.TrimSpace(value), 0, 64)
}

func nonNil[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return values
}

type memoryRegion struct {
	start uint64
	size  uint64
	kind  debugger.PointerTargetKind
	label string
}

func analyzeMemory(
	frames []debugger.Frame,
	globals []debugger.Variable,
	heap []debugger.HeapBlock,
	issues []debugger.MemoryIssue,
	final bool,
) ([]debugger.PointerReference, []debugger.MemoryIssue) {
	stackRegions := make([]memoryRegion, 0)
	pointers := make([]debugger.PointerReference, 0)
	for frameIndex, frame := range frames {
		stackRegions = appendVariableRegions(stackRegions, frame.Args, debugger.PointerTargetStack, fmt.Sprintf("frame[%d].arg", frameIndex))
		stackRegions = appendVariableRegions(stackRegions, frame.Locals, debugger.PointerTargetStack, fmt.Sprintf("frame[%d].local", frameIndex))
		pointers = appendVariablePointers(pointers, frame.Args, fmt.Sprintf("frame[%d].arg", frameIndex))
		pointers = appendVariablePointers(pointers, frame.Locals, fmt.Sprintf("frame[%d].local", frameIndex))
	}

	globalRegions := appendVariableRegions(nil, globals, debugger.PointerTargetGlobal, "global")
	pointers = appendVariablePointers(pointers, globals, "global")
	allocated, freed := heapRegions(heap)

	for i := range pointers {
		target, ok := parseAddress(pointers[i].TargetAddress)
		if !ok {
			pointers[i].TargetKind = debugger.PointerTargetUnknown
			continue
		}
		pointers[i].TargetAddress = formatAddress(target)
		if target == 0 {
			pointers[i].TargetKind = debugger.PointerTargetNull
			continue
		}

		for _, regions := range [][]memoryRegion{stackRegions, globalRegions, allocated, freed} {
			if region, found := containingRegion(regions, target); found {
				pointers[i].TargetKind = region.kind
				pointers[i].TargetLabel = region.label
				break
			}
		}
		if pointers[i].TargetKind == "" {
			pointers[i].TargetKind = debugger.PointerTargetUnknown
		}
	}

	issues = append([]debugger.MemoryIssue{}, issues...)
	for _, pointer := range pointers {
		if pointer.TargetKind != debugger.PointerTargetDangling {
			continue
		}
		address := pointer.SourceAddress
		if address == "" {
			address = pointer.TargetAddress
		}
		issues = append(issues, debugger.MemoryIssue{
			Kind:    debugger.MemoryIssueDanglingPointer,
			Address: address,
			Message: fmt.Sprintf("%s points to freed heap block at %s", pointer.Source, pointer.TargetAddress),
		})
	}
	if final {
		issues = append(issues, leakIssues(heap)...)
	}

	return nonNil(pointers), nonNil(issues)
}

func appendVariableRegions(regions []memoryRegion, variables []debugger.Variable, kind debugger.PointerTargetKind, prefix string) []memoryRegion {
	for _, variable := range variables {
		address, ok := parseAddress(variable.Address)
		if !ok {
			continue
		}
		size := variable.Size
		if size == 0 {
			size = 1
		}
		regions = append(regions, memoryRegion{start: address, size: size, kind: kind, label: prefix + "." + variable.Name})
	}
	return regions
}

func appendVariablePointers(pointers []debugger.PointerReference, variables []debugger.Variable, prefix string) []debugger.PointerReference {
	for _, variable := range variables {
		if !strings.Contains(variable.Type, "*") {
			continue
		}
		pointers = append(pointers, debugger.PointerReference{
			Source:        prefix + "." + variable.Name,
			SourceAddress: canonicalAddress(variable.Address),
			TargetAddress: strings.TrimSpace(variable.Value),
		})
	}
	return pointers
}

func heapRegions(heap []debugger.HeapBlock) (allocated, freed []memoryRegion) {
	for _, block := range heap {
		address, ok := parseAddress(block.Address)
		if !ok {
			continue
		}
		size := block.Size
		if size == 0 {
			size = 1
		}
		region := memoryRegion{start: address, size: size, label: "heap@" + formatAddress(address)}
		if block.Status == debugger.HeapStatusFreed {
			region.kind = debugger.PointerTargetDangling
			freed = append(freed, region)
		} else {
			region.kind = debugger.PointerTargetHeap
			allocated = append(allocated, region)
		}
	}
	return allocated, freed
}

func containingRegion(regions []memoryRegion, address uint64) (memoryRegion, bool) {
	for _, region := range regions {
		if address >= region.start && address-region.start < region.size {
			return region, true
		}
	}
	return memoryRegion{}, false
}

func leakIssues(heap []debugger.HeapBlock) []debugger.MemoryIssue {
	issues := make([]debugger.MemoryIssue, 0)
	for _, block := range heap {
		if block.Status != debugger.HeapStatusAllocated {
			continue
		}
		issues = append(issues, debugger.MemoryIssue{
			Kind:    debugger.MemoryIssueLeak,
			Address: block.Address,
			Message: fmt.Sprintf("%d-byte allocation at %s was not freed", block.Size, block.Address),
		})
	}
	return issues
}

func parseAddress(value string) (uint64, bool) {
	value = strings.TrimSpace(value)
	if value == "0" || value == "(nil)" {
		return 0, true
	}
	start := strings.Index(value, "0x")
	if start < 0 {
		return 0, false
	}
	end := start + 2
	for end < len(value) && strings.ContainsRune("0123456789abcdefABCDEF", rune(value[end])) {
		end++
	}
	if end == start+2 {
		return 0, false
	}
	address, err := strconv.ParseUint(value[start+2:end], 16, 64)
	return address, err == nil
}

func formatAddress(address uint64) string {
	return fmt.Sprintf("0x%x", address)
}

func canonicalAddress(value string) string {
	address, ok := parseAddress(value)
	if !ok {
		return strings.TrimSpace(value)
	}
	return formatAddress(address)
}

func (runtime *Runtime) bestExitSnapshot() *debugger.MemorySnapshot {
	if runtime.finalSnapshot != nil {
		return runtime.finalSnapshot
	}

	seq := runtime.snapshotSeq.Add(1)
	if runtime.lastSnapshot == nil {
		return runtime.emptySnapshotWithSequence(seq)
	}

	last := runtime.lastSnapshot
	issues := append([]debugger.MemoryIssue{}, last.Issues...)
	issues = append(issues, leakIssues(last.Heap)...)
	return &debugger.MemorySnapshot{
		ID:        fmt.Sprintf("snap-%d", seq),
		Frames:    nonNil(last.Frames),
		Globals:   nonNil(last.Globals),
		Heap:      nonNil(last.Heap),
		Pointers:  nonNil(last.Pointers),
		Issues:    nonNil(issues),
		CreatedAt: time.Now().UnixMilli(),
	}
}

func (runtime *Runtime) emptySnapshot() *debugger.MemorySnapshot {
	return runtime.emptySnapshotWithSequence(runtime.snapshotSeq.Add(1))
}

func (runtime *Runtime) emptySnapshotWithSequence(sequence int64) *debugger.MemorySnapshot {
	return &debugger.MemorySnapshot{
		ID:        fmt.Sprintf("snap-%d", sequence),
		Frames:    []debugger.Frame{},
		Globals:   []debugger.Variable{},
		Heap:      []debugger.HeapBlock{},
		Pointers:  []debugger.PointerReference{},
		Issues:    []debugger.MemoryIssue{},
		CreatedAt: time.Now().UnixMilli(),
	}
}
