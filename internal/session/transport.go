package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"

	"github.com/coder/websocket"
)

var errInvalidJSON = errors.New("invalid JSON message")

type incomingMessage struct {
	message InMessage
	err     error
}

func (session *Session) readPump(ctx context.Context) {
	defer session.readWG.Done()
	defer close(session.inCh)
	for {
		_, data, err := session.conn.Read(ctx)
		if err != nil {
			session.deliverIncoming(ctx, incomingMessage{err: err})
			return
		}

		var msg InMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			if !session.deliverIncoming(ctx, incomingMessage{err: errInvalidJSON}) {
				return
			}
			continue
		}

		if !session.deliverIncoming(ctx, incomingMessage{message: msg}) {
			return
		}
	}
}

func (session *Session) deliverIncoming(ctx context.Context, incoming incomingMessage) bool {
	select {
	case session.inCh <- incoming:
		return true
	case <-ctx.Done():
		return false
	}
}

func (session *Session) writeWebSocketMessage(ctx context.Context, msg OutMessage) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshal message: %w", err)
	}
	if err := session.conn.Write(ctx, websocket.MessageText, data); err != nil {
		return err
	}
	return nil
}

func logTransportError(sessionID string, err error) {
	status := websocket.CloseStatus(err)
	if status != websocket.StatusNormalClosure && status != websocket.StatusGoingAway {
		log.Printf("websocket failed for session %s: %v", sessionID, err)
	}
}
