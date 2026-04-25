package sandbox

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"regexp"
	"strings"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/strslice"
	"github.com/docker/docker/client"
	"github.com/docker/docker/errdefs"
	"github.com/docker/docker/pkg/stdcopy"
)

var invalidContainerNameChars = regexp.MustCompile(`[^a-zA-Z0-9_.-]+`)

// owner can read/write, group and others can read only.
const DefaultFileMode int64 = 0644

// Manager é o owner do client do docker
type Manager struct {
	client *client.Client
	config Config
}

// Sandbox is one running container.
type Sandbox struct {
	manager   *Manager
	container string
}

type ExecOptions struct {
	Cmd        []string // comandos pra executar no container, exemplo -> "gcc", "-g", "main.c"....
	WorkingDir string
	Env        []string // var de ambientes pro container
	Stdin      []byte   // stdin pra rodar no cintainer
}

type ExecResult struct {
	ExitCode int
	Stdout   string
	Stderr   string
}

// NewManager validates the config and opens a Docker client
func NewManager(cfg Config) (*Manager, error) {
	if cfg.ImageName == "" {
		return nil, errors.New("sandbox img is null")
	}

	if len(cfg.IdleCommand) == 0 {
		return nil, errors.New("sandbox idle command is required")
	}

	if cfg.ContainerPrefix == "" {
		cfg.ContainerPrefix = defaultContainerPrefix
	}

	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, fmt.Errorf("create docker client: %w", err)
	}

	return &Manager{client: cli, config: cfg}, nil
}

// TODO: remove sandboxes still running before closing the client.
func (m *Manager) Close() error {
	return m.client.Close()
}

// Start creates and runs a new container for the given session.
func (m *Manager) Start(ctx context.Context, sessionID string) (*Sandbox, error) {
	startCtx, cancel := context.WithTimeout(ctx, m.config.StartTimeout) // tempo q deve levar o start
	defer cancel()

	labels := make(map[string]string, len(m.config.Labels)+1)
	maps.Copy(labels, m.config.Labels)
	labels["session_id"] = sessionID

	pidsLimit := m.config.PidsLimit
	hostConfig := &container.HostConfig{
		AutoRemove: true,
		CapDrop:    strslice.StrSlice{"ALL"},
		Resources: container.Resources{
			Memory:    m.config.MemoryBytes,
			NanoCPUs:  m.config.NanoCPUs,
			PidsLimit: &pidsLimit,
		},
		SecurityOpt: []string{"no-new-privileges"},
	}

	if m.config.NetworkDisabled {
		hostConfig.NetworkMode = container.NetworkMode("none")
	}

	containerConfig := &container.Config{
		Image:      m.config.ImageName,
		Cmd:        strslice.StrSlice(m.config.IdleCommand),
		WorkingDir: m.config.WorkingDir,
		User:       m.config.User,
		Labels:     labels,
	}

	resp, err := m.client.ContainerCreate(startCtx, containerConfig, hostConfig, nil, nil, m.containerName(sessionID))
	if err != nil {
		return nil, fmt.Errorf("create sandbox container: %w", err)
	}

	if err := m.client.ContainerStart(startCtx, resp.ID, container.StartOptions{}); err != nil {
		_ = m.client.ContainerRemove(context.Background(), resp.ID, container.RemoveOptions{Force: true})
		return nil, fmt.Errorf("start sandbox container: %w", err)
	}

	return &Sandbox{manager: m, container: resp.ID}, nil
}

func (s *Sandbox) Close(ctx context.Context) error {
	if err := s.manager.client.ContainerRemove(ctx, s.container, container.RemoveOptions{Force: true}); err != nil && !errdefs.IsNotFound(err) {
		return fmt.Errorf("remove sandbox container: %w", err)
	}

	return nil
}

func (s *Sandbox) Exec(ctx context.Context, opts ExecOptions) (*ExecResult, error) {
	resp, err := s.manager.client.ContainerExecCreate(ctx, s.container, container.ExecOptions{
		Cmd:          opts.Cmd,
		WorkingDir:   opts.WorkingDir,
		Env:          opts.Env,
		AttachStdin:  len(opts.Stdin) > 0,
		AttachStdout: true,
		AttachStderr: true,
		Tty:          false,
	})
	if err != nil {
		return nil, fmt.Errorf("create exec: %w", err)
	}

	container, err := s.manager.client.ContainerExecAttach(ctx, resp.ID, container.ExecAttachOptions{Tty: false})

	if err != nil {
		return nil, fmt.Errorf("attach exec: %w", err)
	}
	defer container.Close()

	if len(opts.Stdin) > 0 {
		if _, err := container.Conn.Write(opts.Stdin); err != nil {
			return nil, fmt.Errorf("erro stdin %w", err)
		}
		if err := container.CloseWrite(); err != nil {
			return nil, fmt.Errorf("close exec stdin: %w", err)
		}
	}

	// docker separa stdout e stderr no mesmo stream quando Tty=false.
	// StdCopy le esse stream e separa cada saida no buffer correto
	var stdout, stderr bytes.Buffer
	if _, err := stdcopy.StdCopy(&stdout, &stderr, container.Reader); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("copy exec output: %w", err)
	}

	// Depois que o stream fecha, inspecionamos o exec para descobrir o exit code (se processo deu bom ou n)
	inspect, err := s.manager.client.ContainerExecInspect(ctx, resp.ID)
	if err != nil {
		return nil, fmt.Errorf("inspect err: %w", err)
	}

	return &ExecResult{
		ExitCode: inspect.ExitCode, //
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
	}, nil
}

func (s *Sandbox) WriteFile(ctx context.Context, filePath string, data []byte, mode int64) error {
	if filePath == "" {
		return errors.New("file path is required")
	}
	if mode == 0 {
		mode = DefaultFileMode
	}

	dir := path.Dir(filePath)
	name := path.Base(filePath)
	if dir == "." || dir == "/" || name == "." || name == "/" {
		return fmt.Errorf("invalid file path %q", filePath)
	}

	var archive bytes.Buffer
	tw := tar.NewWriter(&archive)

	if err := tw.WriteHeader(&tar.Header{
		Name: name,
		Mode: mode,
		Size: int64(len(data)),
	}); err != nil {
		return fmt.Errorf("write tar header: %w", err)
	}

	if _, err := tw.Write(data); err != nil {
		return fmt.Errorf("write tar content: %w", err)
	}

	if err := tw.Close(); err != nil {
		return fmt.Errorf("close tar writer: %w", err)
	}

	if err := s.manager.client.CopyToContainer(ctx, s.container, dir, &archive, container.CopyToContainerOptions{}); err != nil {
		return fmt.Errorf("copy file to container: %w", err)
	}

	return nil
}

func (s *Sandbox) ID() string {
	return s.container
}

func (m *Manager) containerName(sessionID string) string {
	sanitized := invalidContainerNameChars.ReplaceAllString(sessionID, "-")
	sanitized = strings.Trim(sanitized, "-_.")

	return fmt.Sprintf("%s-%s", m.config.ContainerPrefix, sanitized)
}
