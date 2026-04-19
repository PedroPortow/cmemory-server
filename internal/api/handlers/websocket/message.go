package websocket

import "encoding/json"

type InMessage struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

type OutMessage struct {
	Type    string `json:"type"`
	Payload any    `json:"payload"`
}
