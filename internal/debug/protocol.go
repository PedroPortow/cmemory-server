package debug

type CommandType string

const (
	CommandStep  CommandType = "step"
	CommandInput CommandType = "input"
)

type Command struct {
	Type CommandType `json:"type"`
	Kind StepKind    `json:"kind,omitempty"`
	Text string      `json:"text,omitempty"`
}

type MessageType string

const (
	MessageEvent   MessageType = "event"
	MessageFailure MessageType = "failure"
)

type Message struct {
	Type  MessageType `json:"type"`
	Event *Event      `json:"event,omitempty"`
	Error string      `json:"error,omitempty"`
}

func EventMessage(event Event) Message {
	return Message{Type: MessageEvent, Event: &event}
}

func FailureMessage(message string) Message {
	return Message{Type: MessageFailure, Error: message}
}
