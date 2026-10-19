package execution

import (
	"bytes"
	"context"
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

// gdb pelo timeout, depois mata o que sobrou do usuário (menos o PID 1) e limpa os coisas pra proxima execucao
const cleanup = "kill -9 -1; find /workspace /tmp -mindepth 1 -delete"

const trace = "timeout -s KILL 20 gdb --quiet -nx --batch -iex 'set auto-load off' -x /opt/gdb-memory-snapshot/trace.py; s=$?; " + cleanup + "; exit $s"

func NewPool(n int) (chan string, error) {
	pool := make(chan string, n)

	for i := range n {
		name := fmt.Sprintf("tcc-worker-%d", i)
		_ = exec.Command("docker", "rm", "-f", name).Run() // limpa as sobras anterores

		out, err := exec.Command("docker", "run", "-d", "--name", name, "--restart", "always", "--init", "-u", "nobody", // n executar como root
			"--network", "none", "--memory", "256m", "--cpus", "1", "--pids-limit", "64", // TODO: validar --cpus 1 na vps com a nova pool
			"--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--read-only",
			"--tmpfs", "/workspace:rw,exec,nosuid,size=64m,mode=1777", // inicializa os diretórios no container
			"--tmpfs", "/tmp:rw,noexec,nosuid,size=8m,mode=1777",
			"tcc-sandbox:dev",
		).CombinedOutput()

		if err != nil {
			return nil, fmt.Errorf("docker run %s: %w: %s", name, err, out)
		}

		pool <- name
	}

	return pool, nil
}

func Run(ctx context.Context, worker string, request Request) ([]byte, error) {
	input, err := json.Marshal(request)

	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)

	defer cancel()

	cmd := exec.CommandContext(ctx, "docker", "exec", "-i", "-u", "runner", worker, "sh", "-c", trace)

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(input), stdout, stderr

	err = cmd.Run()

	if stderr.Len() > 0 {
		log.Printf("%s: %s", worker, stderr)
	}
	if err != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, fmt.Errorf("docker exec: %w", err)
	}
	if stdout.Len() > MaxTraceBytes {
		return nil, errors.New("trace exceeds MaxTraceBytes")
	}

	return stdout.Bytes(), nil
}
