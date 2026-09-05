package worker

import (
	"encoding/json"
	"fmt"
	"time"

	"tcc-server/internal/debug"
)

const pythonBootstrap = "/opt/gdb-memory-snapshot/bootstrap.py"

func (runtime *Runtime) snapshot(final bool) (*debug.MemorySnapshot, error) {
	var args []string
	if final {
		args = append(args, "--final")
	}

	payload, err := runtime.send("memory-snapshot", args...)
	if err != nil {
		return nil, err
	}

	raw := payload.str("json")
	if raw == "" {
		return nil, fmt.Errorf("memory-snapshot returned no json field")
	}

	var currentSnapshot debug.MemorySnapshot
	if err := json.Unmarshal([]byte(raw), &currentSnapshot); err != nil {
		return nil, fmt.Errorf("decode memory-snapshot: %w", err)
	}

	runtime.snapshotSeq++
	currentSnapshot.ID = fmt.Sprintf("snap-%d", runtime.snapshotSeq)
	currentSnapshot.CreatedAt = time.Now().UnixMilli()

	return &currentSnapshot, nil
}

func (runtime *Runtime) bestExitSnapshot() *debug.MemorySnapshot {
	if runtime.finalSnapshot != nil {
		return runtime.finalSnapshot
	}
	runtime.snapshotSeq++
	if runtime.lastSnapshot == nil {
		return runtime.emptySnapshotWithSequence(runtime.snapshotSeq)
	}
	last := runtime.lastSnapshot
	return &debug.MemorySnapshot{
		ID: fmt.Sprintf("snap-%d", runtime.snapshotSeq), Frames: last.Frames,
		Globals: last.Globals, Heap: last.Heap,
		CreatedAt: time.Now().UnixMilli(),
	}
}

func (runtime *Runtime) emptySnapshot() *debug.MemorySnapshot {
	runtime.snapshotSeq++
	return runtime.emptySnapshotWithSequence(runtime.snapshotSeq)
}

func (runtime *Runtime) emptySnapshotWithSequence(sequence int64) *debug.MemorySnapshot {
	return &debug.MemorySnapshot{
		ID: fmt.Sprintf("snap-%d", sequence), Frames: []debug.Frame{}, Globals: []debug.Variable{},
		Heap:      []debug.HeapBlock{},
		CreatedAt: time.Now().UnixMilli(),
	}
}
