package session

import "encoding/json"

type MessageType string

const (
	MsgStart MessageType = "start"
	MsgStop  MessageType = "stop"

	EventReady        MessageType = "ready"
	EventCompiled     MessageType = "compiled"
	EventCompileError MessageType = "compile_error"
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
