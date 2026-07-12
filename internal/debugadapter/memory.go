package debugadapter

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"time"

	"tcc-server/internal/debugger"
)

// snapshot da call stack inteira. currentFile (vindo do frame parado)
// filtra os globais pra nao puxar simbolos merdas
func (runtime *Runtime) snapshot(currentFile, threadID string) (*debugger.MemorySnapshot, error) {
	frames, err := runtime.listFrames(threadID)
	if err != nil {
		return nil, fmt.Errorf("list frames: %w", err)
	}
	fmt.Fprintf(os.Stderr, "[snapshot] frames=%d\n", len(frames))

	globals, err := runtime.listGlobals(currentFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "list globals: %v\n", err)
		globals = nil
	}
	fmt.Fprintf(os.Stderr, "[snapshot] globals=%d\n", len(globals))

	heap, err := runtime.evaluateHeap()
	if err != nil {
		fmt.Fprintf(os.Stderr, "list heap: %v\n", err)
		heap = nil
	}
	fmt.Fprintf(os.Stderr, "[snapshot] heap=%d\n", len(heap))

	seq := runtime.snapshotSeq.Add(1)
	return &debugger.MemorySnapshot{
		ID:        fmt.Sprintf("snap-%d", seq),
		Frames:    frames,
		Globals:   globals,
		Heap:      heap,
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

	count, err := strconv.ParseUint(rawCount, 10, 64)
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
		size, err := strconv.ParseUint(rawSize, 10, 64)
		if err != nil {
			return blocks, fmt.Errorf("parse record %d size %q: %w", i, rawSize, err)
		}

		blocks = append(blocks, debugger.HeapBlock{Address: addr, Size: size})
	}

	return blocks, nil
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

		frame := debugger.Frame{Function: function, File: file, Line: line}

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

		v := debugger.Variable{Name: name, Type: typ, Value: value}

		if isArg, _ := entry["arg"].(string); isArg == "1" {
			args = append(args, v)
			continue
		}

		// Address e best-effort: optimized-out ou registrador retorna erro.
		v.Address, _ = runtime.evaluateInFrame(threadID, level, "(void*)&"+name)
		locals = append(locals, v)
	}

	return args, locals, nil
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

	if raw, mErr := json.MarshalIndent(result, "", "  "); mErr == nil {
		fmt.Fprintf(os.Stderr, "[listGlobals] raw result:\n%s\n", raw)
	}

	payload, _ := result["payload"].(map[string]any)
	symbols, _ := payload["symbols"].(map[string]any)
	debug, _ := symbols["debug"].([]any)
	fmt.Fprintf(os.Stderr, "[listGlobals] debug-files=%d\n", len(debug))

	var vars []debugger.Variable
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

			vars = append(vars, debugger.Variable{
				Name:    name,
				Type:    typ,
				Value:   value,
				Address: addr,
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
	fmt.Fprintf(os.Stderr, "[evaluate] expr=%q opts=%v\n", expr, opts)
	result, err := runtime.gdb.CheckedSend("data-evaluate-expression",
		append(opts, evaluateExpressionArgument(expr))...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[evaluate] err=%v\n", err)
		return "", err
	}
	payload, _ := result["payload"].(map[string]any)
	value, _ := payload["value"].(string)
	return value, nil
}

func evaluateExpressionArgument(expr string) string {
	return expr
}
