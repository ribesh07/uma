package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Project is one Docker Compose project
type Project struct {
	Name   string
	Status string // like "running(2)" or "exited(3)"
	Files  []string
	New    bool // has a compose file but no containers yet
	Saved  bool // made in uma, see saved.go
}

// Running tells if at least one container of the project is up
func (p Project) Running() bool {
	return strings.Contains(p.Status, "running")
}

// Dir is the folder of the compose file
func (p Project) Dir() string {
	if len(p.Files) == 0 {
		return ""
	}
	return filepath.Dir(p.Files[0])
}

// ComposeVersion also tells if compose is installed
func (c *Client) ComposeVersion(ctx context.Context) (string, error) {
	return c.Output(ctx, "compose", "version", "--short")
}

// Projects lists all projects, also the saved ones and the one in dir if they were never started
func (c *Client) Projects(ctx context.Context, dir, savedDir string) ([]Project, error) {
	out, err := c.Output(ctx, "compose", "ls", "--all", "--format", "json")
	if err != nil {
		return nil, err
	}
	projects, err := parseProjects(out)
	if err != nil {
		return nil, err
	}
	projects = addSaved(projects, savedDir)

	file := composeFile(dir)
	if file == "" || filepath.Dir(dir) == savedDir {
		return projects, nil
	}
	name, err := c.projectName(ctx, file)
	if err != nil {
		// the other projects are still useful
		return projects, fmt.Errorf("%s: %w", file, err)
	}
	for _, p := range projects {
		if p.Name == name {
			return projects, nil
		}
	}
	return append(projects, Project{Name: name, Status: "not started", Files: []string{file}, New: true}), nil
}

func parseProjects(out string) ([]Project, error) {
	var rows []struct {
		Name, Status, ConfigFiles string
	}
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		return nil, fmt.Errorf("read docker compose ls: %w", err)
	}
	var projects []Project
	for _, r := range rows {
		p := Project{Name: r.Name, Status: r.Status}
		if r.ConfigFiles != "" {
			p.Files = strings.Split(r.ConfigFiles, ",")
		}
		projects = append(projects, p)
	}
	return projects, nil
}

// composeFile finds the compose file in a folder, in the order docker uses
func composeFile(dir string) string {
	for _, name := range []string{"compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml"} {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}

// projectName reads only the name, the rest can hold passwords
func (c *Client) projectName(ctx context.Context, file string) (string, error) {
	out, err := c.Output(ctx, "compose", "--file", file, "config", "--format", "json")
	if err != nil {
		return "", err
	}
	var config struct{ Name string }
	if err := json.Unmarshal([]byte(out), &config); err != nil {
		return "", err
	}
	return config.Name, nil
}

// UpArgs creates or updates the project from its compose files
func (p Project) UpArgs() ([]string, error) {
	if len(p.Files) == 0 {
		return nil, errors.New("the compose file of " + p.Name + " is not known")
	}
	args := []string{"compose", "--project-name", p.Name}
	for _, file := range p.Files {
		if _, err := os.Stat(file); err != nil {
			return nil, fmt.Errorf("compose file is gone: %s", file)
		}
		args = append(args, "--file", file)
	}
	return append(args, "up", "--detach"), nil
}

// Args is for start, stop, restart and down. These need no compose file.
func (p Project) Args(command ...string) []string {
	return append([]string{"compose", "--project-name", p.Name}, command...)
}

// ComposeLogs builds a command that shows the logs of every container
func (c *Client) ComposeLogs(ctx context.Context, p Project, follow bool) *exec.Cmd {
	args := p.Args("logs", "--tail", "200")
	if follow {
		args = append(args, "--follow")
	}
	return c.Command(ctx, args...)
}
