package client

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

	"tcc-server/internal/debug"
	"tcc-server/internal/sandbox"
)

const workerPath = "/usr/local/bin/gdb-worker"

var (
	_               debug.Debugger = (*Client)(nil)
	errClientClosed                = errors.New("debug worker client is closed")
)

type Sandbox interface {
	WorkingDir() string
	StartAttachedExec(context.Context, sandbox.ExecOptions) (*sandbox.AttachedExec, error)
}

type Client struct {
	exec *sandbox.AttachedExec

	ctx    context.Context
	cancel context.CancelFunc

	encoder      *json.Encoder
	encoderMutex sync.Mutex
	updates      chan debug.Update

	wg        sync.WaitGroup
	closeOnce sync.Once
	closeErr  error
}

func Launch(ctx context.Context, sb Sandbox, binaryPath string) (*Client, error) {
	if binaryPath == "" {
		return nil, errors.New("debug binary path is required")
	}

	clientCtx, cancel := context.WithCancel(ctx)
	exec, err := sb.StartAttachedExec(clientCtx, sandbox.ExecOptions{
		Cmd:        []string{workerPath, "--binary", binaryPath},
		WorkingDir: sb.WorkingDir(),
	})
	if err != nil {
		cancel()
		return nil, err
	}

	client := &Client{
		exec:    exec,
		ctx:     clientCtx,
		cancel:  cancel,
		encoder: json.NewEncoder(exec.Stdin),
		updates: make(chan debug.Update, 16),
	}
	client.wg.Add(2)
	go client.readMessages()
	go client.readStderr()
	return client, nil
}

func (client *Client) Updates() <-chan debug.Update { return client.updates }

func (client *Client) Step(kind debug.StepKind) error {
	return client.send(debug.Command{Type: debug.CommandStep, Kind: kind})
}

func (client *Client) Input(text string) error {
	return client.send(debug.Command{Type: debug.CommandInput, Text: text})
}

func (client *Client) Close() error {
	client.closeOnce.Do(func() {
		client.cancel()
		client.closeErr = client.exec.Close()
		client.wg.Wait()
	})
	return client.closeErr
}

func (client *Client) send(command debug.Command) error {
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
	if err := client.encoder.Encode(command); err != nil {
		return fmt.Errorf("send debug worker command %q: %w", command.Type, err)
	}
	return nil
}

func (client *Client) readMessages() {
	defer client.wg.Done()
	defer close(client.updates)

	decoder := json.NewDecoder(client.exec.Stdout)
	workerExitedNormally := false
	for {
		var message debug.Message
		if err := decoder.Decode(&message); err != nil {
			if client.ctx.Err() != nil {
				return
			}
			if errors.Is(err, io.EOF) {
				if workerExitedNormally {
					return
				}
				client.reportError(errors.New("debug worker exited unexpectedly"))
			} else {
				client.reportError(fmt.Errorf("decode debug worker message: %w", err))
			}
			return
		}

		switch message.Type {
		case debug.MessageEvent:
			if message.Event == nil {
				client.reportError(errors.New("debug worker sent an empty event message"))
				return
			}
			if !client.report(debug.Update{Event: *message.Event}) {
				return
			}
			workerExitedNormally = message.Event.Type == debug.EventExited
		case debug.MessageFailure:
			if message.Error == "" {
				message.Error = "debug worker failed"
			}
			client.reportError(errors.New(message.Error))
			return
		default:
			client.reportError(fmt.Errorf("unknown debug worker message type %q", message.Type))
			return
		}
	}
}

func (client *Client) report(update debug.Update) bool {
	select {
	case client.updates <- update:
		return true
	case <-client.ctx.Done():
		return false
	}
}

func (client *Client) reportError(err error) { client.report(debug.Update{Err: err}) }

func (client *Client) readStderr() {
	defer client.wg.Done()

	reader := bufio.NewReader(client.exec.Stderr)
	for {
		line, err := reader.ReadString('\n')
		if line != "" {
			log.Printf("gdb-worker: %s", strings.TrimSuffix(line, "\n"))
		}
		if err != nil {
			if !errors.Is(err, io.EOF) && client.ctx.Err() == nil {
				log.Printf("read gdb-worker stderr: %v", err)
			}
			return
		}
	}
}
