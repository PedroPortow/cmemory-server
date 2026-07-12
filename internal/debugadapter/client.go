package debugadapter

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"sync"

	"tcc-server/internal/debugger"
	"tcc-server/internal/sandbox"
)

const runtimePath = "/usr/local/bin/gdb-runner" // path do amigo

var _ debugger.Debugger = (*Client)(nil) // q bonito, client tem q implementar a interface Debugger

// conversa com o runtime dentro do container, isso roda no server
type Client struct {
	exec *sandbox.AttachedExec

	encoder      *json.Encoder
	encoderMutex sync.Mutex

	events chan debugger.Event
	errs   chan error

	closeOnce sync.Once
}

func Start(ctx context.Context, sadnbox *sandbox.Sandbox) (*Client, error) {
	exec, err := sadnbox.StartAttachedExec(ctx, sandbox.ExecOptions{
		Cmd:        []string{runtimePath},
		WorkingDir: "/workspace",
	})
	if err != nil {
		return nil, err
	}

	client := &Client{
		exec:    exec,
		encoder: json.NewEncoder(exec.Stdin),
		events:  make(chan debugger.Event, 16),
		errs:    make(chan error, 1),
	}

	go client.readEvents()
	go logStderr(exec.Stderr)

	return client, nil
}

func (client *Client) Events() <-chan debugger.Event {
	return client.events
}

func (client *Client) Errors() <-chan error {
	return client.errs
}

func (client *Client) Start(binaryPath string) error {
	return client.send(Command{
		Type:       CommandStart,
		BinaryPath: binaryPath,
	})
}

func (client *Client) Step(kind debugger.StepKind) error {
	return client.send(Command{Type: CommandStep, Kind: kind})
}

func (client *Client) Input(text string) error {
	return client.send(Command{Type: CommandInput, Text: text})
}

func (client *Client) Stop() error {
	return client.send(Command{Type: CommandStop})
}

func (client *Client) Close() error {
	var err error
	client.closeOnce.Do(func() {
		err = client.exec.Close()
	})
	return err
}

func (client *Client) send(cmd Command) error {
	client.encoderMutex.Lock()
	defer client.encoderMutex.Unlock()

	if err := client.encoder.Encode(cmd); err != nil {
		return fmt.Errorf("send debug runtime command %q: %w", cmd.Type, err)
	}

	return nil
}

func (client *Client) readEvents() {
	defer close(client.events)

	scanner := bufio.NewScanner(client.exec.Stdout)
	for scanner.Scan() {
		var event debugger.Event
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			client.reportError(fmt.Errorf("decode debug runtime event: %w", err))
			continue
		}

		client.events <- event
	}

	if err := scanner.Err(); err != nil {
		client.reportError(fmt.Errorf("read debug runtime stdout: %w", err))
	}
}

func (client *Client) reportError(err error) {
	select {
	case client.errs <- err:
	default:
	}
}

func logStderr(stderr io.Reader) {
	scanner := bufio.NewScanner(stderr)
	for scanner.Scan() {
		log.Printf("gdb-runner stderr: %s", scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		log.Printf("gdb-runner stderr read failed: %v", err)
	}
}
