package session

import (
	"encoding/json"

	"tcc-server/internal/debugger"
)

type MessageType string

const (
	MsgStart      MessageType = "start"
	MsgStartDebug MessageType = "start_debug"

	MsgDebugNext     MessageType = "debug_next"      // step over
	MsgDebugStepInto MessageType = "debug_step_into" // step into
	MsgDebugStepOut  MessageType = "debug_step_out"  // step out (finish frame)
	MsgDebugContinue MessageType = "debug_continue"  // continue until breakpoint/exit
	MsgDebugInput    MessageType = "debug_input"     // stdin for the target program

	MsgStopDebug MessageType = "stop_debug"
	MsgStop      MessageType = "stop"

	EventReady        MessageType = "ready"
	EventCompiled     MessageType = "compiled"
	EventCompileError MessageType = "compile_error"
	EventDebugStarted MessageType = "debug_started"
	EventDebugRunning MessageType = "debug_running"
	EventDebugPaused  MessageType = "debug_paused"
	EventDebugExited  MessageType = "debug_exited"
	EventDebugOutput  MessageType = "debug_output"
	EventError        MessageType = "error"
)

type InMessage struct {
	Type    MessageType     `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

type OutMessage struct {
	Type    MessageType `json:"type"`
	Payload any         `json:"payload"`
}

type StartPayload struct {
	Source string `json:"source"`
}

type ReadyPayload struct {
	SessionID string `json:"sessionId"`
}

type CompiledPayload struct {
	SourcePath string `json:"sourcePath"`
	BinaryPath string `json:"binaryPath"`
	Stdout     string `json:"stdout"`
	Stderr     string `json:"stderr"`
}

type CompileErrorPayload struct {
	Stderr string `json:"stderr"`
}

type DebugPausedPayload struct {
	Reason   string                   `json:"reason,omitempty"`
	File     string                   `json:"file,omitempty"`
	Line     int                      `json:"line,omitempty"`
	Function string                   `json:"function,omitempty"`
	Memory   *debugger.MemorySnapshot `json:"memory,omitempty"`
}

type DebugExitedPayload struct {
	Reason   string                   `json:"reason,omitempty"`
	ExitCode string                   `json:"exitCode,omitempty"`
	Memory   *debugger.MemorySnapshot `json:"memory,omitempty"`
}

type DebugOutputPayload struct {
	Output string `json:"output"`
}

type InputPayload struct {
	Text string `json:"text"`
}

type ErrorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func DecodePayload[T any](msg InMessage) (T, error) {
	var payload T
	if len(msg.Payload) == 0 {
		return payload, nil
	}

	err := json.Unmarshal(msg.Payload, &payload)
	return payload, err
}
