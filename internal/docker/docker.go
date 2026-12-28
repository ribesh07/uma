package docker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"

	"github.com/ribesh07/uma/internal/system"
)

var (
	ErrNotInstalled = errors.New("docker is not installed, run: uma install")
	ErrNoPermission = errors.New("your user cannot use docker yet, log out and in again (or run: newgrp docker)")
	ErrNotRunning   = errors.New("docker is not running, run: uma install (or: sudo systemctl start docker)")
)

// Client runs docker commands
type Client struct {
	prefix []string // "docker", or "sudo -n docker"
}

// Container is one row of docker ps
type Container struct {
	ID     string `json:"ID"`
	Name   string `json:"Names"`
	Image  string `json:"Image"`
	State  string `json:"State"`
	Status string `json:"Status"`
	Ports  string `json:"Ports"`
}

// Running tells if the container is up
func (c Container) Running() bool {
	return c.State == "running"
}

// Connect checks that docker works for this user
func Connect(ctx context.Context) (*Client, error) {
	return connect(ctx, []string{"docker"})
}

// ConnectWithSudo also tries sudo, needed right after docker was installed
func ConnectWithSudo(ctx context.Context) (*Client, error) {
	client, err := Connect(ctx)
	if errors.Is(err, ErrNoPermission) {
		if c, sudoErr := connect(ctx, []string{"sudo", "-n", "docker"}); sudoErr == nil {
			return c, nil
		}
	}
	return client, err
}

func connect(ctx context.Context, prefix []string) (*Client, error) {
	if _, err := exec.LookPath("docker"); err != nil {
		return nil, ErrNotInstalled
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	c := &Client{prefix: prefix}
	if _, err := c.Output(ctx, "version", "--format", "{{.Server.Version}}"); err != nil {
		if strings.Contains(err.Error(), "permission denied") {
			return nil, ErrNoPermission
		}
		return nil, fmt.Errorf("%w\n%v", ErrNotRunning, err)
	}
	return c, nil
}

// Command builds a docker command without running it
func (c *Client) Command(ctx context.Context, args ...string) *exec.Cmd {
	full := append(append([]string{}, c.prefix...), args...)
	return exec.CommandContext(ctx, full[0], full[1:]...)
}

// Output runs a docker command and returns what it prints
func (c *Client) Output(ctx context.Context, args ...string) (string, error) {
	var stdout, stderr bytes.Buffer
	cmd := c.Command(ctx, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return "", errors.New(msg)
		}
		return "", err
	}
	return strings.TrimSpace(stdout.String()), nil
}

// Stream runs a docker command and writes all output to w.
// It is detached so Ctrl+C does not stop an image pull half way.
func (c *Client) Stream(ctx context.Context, w io.Writer, args ...string) error {
	cmd := c.Command(ctx, args...)
	cmd.Stdout, cmd.Stderr = w, w
	system.Detach(cmd)
	return cmd.Run()
}

// List returns containers, running ones first. An empty project means all.
func (c *Client) List(ctx context.Context, project string) ([]Container, error) {
	args := []string{"ps", "--all", "--no-trunc", "--format", "{{json .}}"}
	if project != "" {
		args = append(args, "--filter", "label=com.docker.compose.project="+project)
	}
	out, err := c.Output(ctx, args...)
	if err != nil {
		return nil, err
	}
	return parseContainers(out)
}

func parseContainers(out string) ([]Container, error) {
	var running, stopped []Container
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var ct Container
		if err := json.Unmarshal([]byte(line), &ct); err != nil {
			return nil, fmt.Errorf("read docker ps: %w", err)
		}
		if ct.Running() {
			running = append(running, ct)
		} else {
			stopped = append(stopped, ct)
		}
	}
	return append(running, stopped...), nil
}

// Start starts a stopped container
func (c *Client) Start(ctx context.Context, name string) error {
	_, err := c.Output(ctx, "start", name)
	return err
}

// Stop stops a running container
func (c *Client) Stop(ctx context.Context, name string) error {
	_, err := c.Output(ctx, "stop", name)
	return err
}

// Restart restarts a container
func (c *Client) Restart(ctx context.Context, name string) error {
	_, err := c.Output(ctx, "restart", name)
	return err
}

// Logs builds a command that prints logs, and keeps following if asked
func (c *Client) Logs(ctx context.Context, name string, follow bool) *exec.Cmd {
	args := []string{"logs", "--tail", "500"}
	if follow {
		args = append(args, "--follow")
	}
	return c.Command(ctx, append(args, name)...)
}

// Shell builds a command that opens bash, or sh when bash is missing
func (c *Client) Shell(ctx context.Context, name string) *exec.Cmd {
	return c.Command(ctx, "exec", "-it", name, "sh", "-c", "command -v bash >/dev/null && exec bash || exec sh")
}
