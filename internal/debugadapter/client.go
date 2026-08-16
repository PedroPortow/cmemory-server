package debugadapter

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"strings"
	"sync"

	"tcc-server/internal/debugger"
	"tcc-server/internal/sandbox"
)

const runtimePath = "/usr/local/bin/gdb-runner"

var (
	_               debugger.Debugger = (*Client)(nil)
	errClientClosed                   = errors.New("debug runtime client is closed")
)

// Client exchanges commands and events with gdb-runner inside a sandbox.
type Client struct {
	exec *sandbox.AttachedExec

	ctx    context.Context
	cancel context.CancelFunc

	encoder      *json.Encoder
	encoderMutex sync.Mutex

	updates chan debugger.Update

	wg        sync.WaitGroup
	closeOnce sync.Once
	closeErr  error
}

func Start(ctx context.Context, sb *sandbox.Sandbox) (*Client, error) {
	clientCtx, cancel := context.WithCancel(ctx)
	exec, err := sb.StartAttachedExec(clientCtx, sandbox.ExecOptions{
		Cmd:        []string{runtimePath},
		WorkingDir: sb.WorkingDir(),
	})
	if err != nil {
		cancel()
		return nil, err
	}

	return newClientWithCancel(clientCtx, cancel, exec), nil
}
func newClient(ctx context.Context, exec *sandbox.AttachedExec) *Client {
	clientCtx, cancel := context.WithCancel(ctx)
	return newClientWithCancel(clientCtx, cancel, exec)
}

func newClientWithCancel(ctx context.Context, cancel context.CancelFunc, exec *sandbox.AttachedExec) *Client {
	client := &Client{
		exec:    exec,
		ctx:     ctx,
		cancel:  cancel,
		encoder: json.NewEncoder(exec.Stdin),
		updates: make(chan debugger.Update, 16),
	}

	client.wg.Add(2)
	go client.readEvents()
	go client.readStderr()
	return client
}

func (client *Client) Updates() <-chan debugger.Update { return client.updates }

func (client *Client) Start(binaryPath string) error {
	return client.send(Command{Type: CommandStart, BinaryPath: binaryPath})
}

func (client *Client) Step(kind debugger.StepKind) error {
	return client.send(Command{Type: CommandStep, Kind: kind})
}

func (client *Client) Input(text string) error {
	return client.send(Command{Type: CommandInput, Text: text})
}

func (client *Client) Stop() error { return client.send(Command{Type: CommandStop}) }

func (client *Client) Close() error {
	client.closeOnce.Do(func() {
		client.cancel()
		client.closeErr = client.exec.Close()
		client.wg.Wait()
	})
	return client.closeErr
}

func (client *Client) send(cmd Command) error {
	select {
	case <-client.ctx.Done():
		return errClientClosed
	default:
	}

	client.encoderMutex.Lock()
	defer client.encoderMutex.Unlock()

	select {
	case <-client.ctx.Done():
		return errClientClosed
	default:
	}
	if err := client.encoder.Encode(cmd); err != nil {
		return fmt.Errorf("send debug runtime command %q: %w", cmd.Type, err)
	}
	return nil
}

func (client *Client) readEvents() {
	defer client.wg.Done()
	defer close(client.updates)

	decoder := json.NewDecoder(client.exec.Stdout)
	for {
		var event debugger.Event
		if err := decoder.Decode(&event); err != nil {
			if errors.Is(err, io.EOF) {
				if client.ctx.Err() == nil {
					client.reportError(errors.New("debug runtime exited unexpectedly"))
				}
				return
			}
			if client.ctx.Err() == nil {
				client.reportError(fmt.Errorf("decode debug runtime event: %w", err))
			}
			return
		}

		select {
		case client.updates <- debugger.Update{Event: event}:
		case <-client.ctx.Done():
			return
		}
	}
}

func (client *Client) reportError(err error) {
	select {
	case client.updates <- debugger.Update{Err: err}:
	case <-client.ctx.Done():
	}
}

func (client *Client) readStderr() {
	defer client.wg.Done()

	reader := bufio.NewReader(client.exec.Stderr)
	for {
		line, err := reader.ReadString('\n')
		if line != "" {
			log.Printf("gdb-runner: %s", strings.TrimSuffix(line, "\n"))
		}
		if err != nil {
			if !errors.Is(err, io.EOF) && client.ctx.Err() == nil {
				log.Printf("read gdb-runner stderr: %v", err)
			}
			return
		}
	}
}
