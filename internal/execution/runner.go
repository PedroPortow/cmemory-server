package execution

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os/exec"
	"time"
)

const MaxTraceBytes = 32 << 20

type Request struct {
	Source string `json:"source"`
	Stdin  string `json:"stdin"`
}

// Run executa o programa num container descartável e devolve o trace.
// Quem compila, roda e monta o JSON é o trace.py.
func Run(ctx context.Context, request Request) ([]byte, error) {
	input, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)

	defer cancel()

	name := "gdb-sandbox-" + rand.Text()
	cmd := exec.CommandContext(ctx, "docker", "run", "--rm", "-i", "--name", name,
		"--network", "none", "--memory", "256m", "--cpus", "0.5", "--pids-limit", "64",
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--read-only",
		"--tmpfs", "/workspace:rw,exec,nosuid,size=64m,mode=1777",
		"--tmpfs", "/tmp:rw,noexec,nosuid,size=8m,mode=1777",
		"tcc-sandbox:dev",
	)
	// matar o cliente docker não para o container
	cmd.Cancel = func() error {
		return exec.Command("docker", "rm", "-f", name).Run()
	}

	stdout, stderr := &capped{max: MaxTraceBytes + 1}, &capped{max: 64 << 10}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(input), stdout, stderr

	err = cmd.Run()
	if stderr.Len() > 0 {
		log.Printf("%s: %s", name, stderr)
	}
	if err != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, fmt.Errorf("docker run: %w", err)
	}
	if stdout.Len() > MaxTraceBytes {
		return nil, errors.New("trace exceeds MaxTraceBytes")
	}

	return stdout.Bytes(), nil
}

// capped guarda só os primeiros max bytes e descarta o resto sem travar o docker.
type capped struct {
	bytes.Buffer
	max int
}

func (c *capped) Write(p []byte) (int, error) {
	c.Buffer.Write(p[:min(len(p), max(0, c.max-c.Len()))])
	return len(p), nil
}
