package external

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/ribesh07/uma/internal/docker"
	"github.com/ribesh07/uma/internal/system"
)

const (
	label   = "dev.uma.managed"
	network = "uma-net" // lets DBX reach databases by container name
)

// Status is the live state of a service
type Status struct {
	Service Service
	Exists  bool
	Running bool
	Port    int // main port on this machine, 0 when stopped
}

// Address is the link or connection string, empty when stopped
func (s Status) Address() string {
	switch {
	case !s.Running || s.Port == 0:
		return ""
	case s.Service.Web:
		return fmt.Sprintf("http://localhost:%d", s.Port)
	default:
		return fmt.Sprintf(s.Service.Connect, s.Port)
	}
}

// Manager starts and stops services
type Manager struct {
	Docker *docker.Client
}

// parts of docker inspect that uma needs
type inspect struct {
	State struct {
		Running bool
	}
	Config struct {
		Labels map[string]string
	}
	NetworkSettings struct {
		Ports map[string][]struct {
			HostPort string
		}
	}
}

// Status reads the state of one service
func (m *Manager) Status(ctx context.Context, s Service) (Status, error) {
	status := Status{Service: s}

	// ps lists nothing for a missing container, so no error text to parse
	id, err := m.Docker.Output(ctx, "ps", "--all", "--quiet", "--filter", "name=^/?"+s.ContainerName()+"$")
	if err != nil || id == "" {
		return status, err
	}
	out, err := m.Docker.Output(ctx, "container", "inspect", s.ContainerName())
	if err != nil {
		return status, err
	}
	var found []inspect
	if err := json.Unmarshal([]byte(out), &found); err != nil || len(found) == 0 {
		return status, fmt.Errorf("read docker inspect for %s: %v", s.ContainerName(), err)
	}

	// never touch a container that someone else made
	if found[0].Config.Labels[label] != "true" {
		return status, fmt.Errorf("a container named %s exists but uma did not create it", s.ContainerName())
	}

	status.Exists = true
	status.Running = found[0].State.Running
	bindings := found[0].NetworkSettings.Ports[fmt.Sprintf("%d/tcp", s.Ports[0].Container)]
	if len(bindings) > 0 {
		status.Port, _ = strconv.Atoi(bindings[0].HostPort)
	}
	return status, nil
}

// Start makes sure the service is running, it is safe to call twice
func (m *Manager) Start(ctx context.Context, s Service, log io.Writer) error {
	status, err := m.Status(ctx, s)
	if err != nil || status.Running {
		return err
	}

	if status.Exists {
		if err := m.Docker.Start(ctx, s.ContainerName()); err == nil {
			return nil
		}
		// the old port may be taken now, so make the container again
		// data is safe because it lives in the named volume
		if _, err := m.Docker.Output(ctx, "rm", s.ContainerName()); err != nil {
			return err
		}
	}
	return m.create(ctx, s, log)
}

// create pulls the image and runs a new container
func (m *Manager) create(ctx context.Context, s Service, log io.Writer) error {
	if _, err := m.Docker.Output(ctx, "image", "inspect", s.Image); err != nil {
		if err := m.Docker.Stream(ctx, log, "pull", s.Image); err != nil {
			return fmt.Errorf("pull %s: %w", s.Image, err)
		}
	}
	if err := m.ensureNetwork(ctx); err != nil {
		return err
	}

	// the label proves later that uma made this volume
	if s.Volume != "" {
		if _, err := m.Docker.Output(ctx, "volume", "create", "--label", label+"=true", s.VolumeName()); err != nil {
			return err
		}
	}
	args, err := runArgs(s)
	if err != nil {
		return err
	}
	if _, err := m.Docker.Output(ctx, args...); err != nil {
		// remove the half made container so the next try starts clean
		_, _ = m.Docker.Output(ctx, "rm", s.ContainerName())
		return err
	}
	return nil
}

// ensureNetwork creates the shared network once
func (m *Manager) ensureNetwork(ctx context.Context) error {
	if _, err := m.Docker.Output(ctx, "network", "inspect", network); err == nil {
		return nil
	}
	_, err := m.Docker.Output(ctx, "network", "create", "--label", label+"=true", network)
	if err != nil {
		// another goroutine may have created it first
		if _, again := m.Docker.Output(ctx, "network", "inspect", network); again == nil {
			return nil
		}
	}
	return err
}

// runArgs builds the docker run command for a service
func runArgs(s Service) ([]string, error) {
	args := []string{
		"run", "--detach", "--name", s.ContainerName(),
		"--label", label + "=true", "--network", network,
	}
	for _, p := range s.Ports {
		host, err := system.FreePort(p.Host)
		if err != nil {
			return nil, err
		}
		args = append(args, "--publish", fmt.Sprintf("127.0.0.1:%d:%d", host, p.Container))
	}
	for _, env := range s.Env {
		args = append(args, "--env", env)
	}
	if s.Volume != "" {
		args = append(args, "--volume", s.VolumeName()+":"+s.Volume)
	}
	return append(args, s.Image), nil
}

// Stop stops the service and keeps its data
func (m *Manager) Stop(ctx context.Context, s Service) error {
	status, err := m.Status(ctx, s)
	if err != nil || !status.Running {
		return err
	}
	return m.Docker.Stop(ctx, s.ContainerName())
}

// HasData tells if uma keeps data for this service
func (m *Manager) HasData(ctx context.Context, s Service) (bool, error) {
	if s.Volume == "" {
		return false, nil
	}
	name, err := m.Docker.Output(ctx, "volume", "ls", "--quiet", "--filter", "name=^"+s.VolumeName()+"$")
	if err != nil || name == "" {
		return false, err
	}
	labels, err := m.Docker.Output(ctx, "volume", "inspect", "--format", "{{json .Labels}}", s.VolumeName())
	return ownVolume(labels), err
}

// ownVolume accepts our label, or no labels at all like the first uma version made.
// Docker Compose and others put their own labels on a volume.
func ownVolume(labels string) bool {
	var found map[string]string
	if err := json.Unmarshal([]byte(labels), &found); err != nil {
		return false
	}
	return len(found) == 0 || found[label] == "true"
}

// VolumeSize returns the size of the data, like "48.2MB". This can take a while.
func (m *Manager) VolumeSize(ctx context.Context, s Service) (string, error) {
	out, err := m.Docker.Output(ctx, "system", "df", "--verbose", "--format", "{{json .Volumes}}")
	if err != nil {
		return "", err
	}
	var volumes []struct{ Name, Size string }
	if err := json.Unmarshal([]byte(out), &volumes); err != nil {
		return "", fmt.Errorf("read docker system df: %w", err)
	}
	for _, v := range volumes {
		if v.Name == s.VolumeName() {
			return v.Size, nil
		}
	}
	return "", nil
}

// Remove deletes the container, and its data only when asked
func (m *Manager) Remove(ctx context.Context, s Service, data bool) error {
	status, err := m.Status(ctx, s)
	if err != nil {
		return err
	}
	if status.Running {
		if err := m.Docker.Stop(ctx, s.ContainerName()); err != nil {
			return err
		}
	}
	if status.Exists {
		if _, err := m.Docker.Output(ctx, "rm", s.ContainerName()); err != nil {
			return err
		}
	}
	if !data {
		return nil
	}
	has, err := m.HasData(ctx, s)
	if err != nil || !has {
		return err
	}
	_, err = m.Docker.Output(ctx, "volume", "rm", s.VolumeName())
	return err
}

// WaitWeb waits until the page of a service answers
func (m *Manager) WaitWeb(ctx context.Context, url string) error {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return err
		}
		if resp, err := http.DefaultClient.Do(req); err == nil {
			resp.Body.Close()
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%s did not answer in time, check its logs", url)
		case <-time.After(300 * time.Millisecond):
		}
	}
}
