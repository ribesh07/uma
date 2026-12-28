package install

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"

	"github.com/ribesh07/uma/internal/catalog"
	"github.com/ribesh07/uma/internal/docker"
	"github.com/ribesh07/uma/internal/system"
	"github.com/ribesh07/uma/internal/versions"
)

// need is something uma uses. It is ready when fix is nil.
type need struct {
	id   string
	name string
	text string // what is there, or what will happen
	sudo bool
	fix  func() error
}

// findNeeds checks everything uma uses. Add new needs here.
func findNeeds(ctx context.Context, dir string) []need {
	needs := []need{dockerNeed(ctx, dir)}
	// a missing Docker brings compose along
	if system.HasBinary("docker") {
		needs = append(needs, composeNeed(dir))
	}
	return append(needs, managerNeed(dir), librariesNeed(dir))
}

func dockerNeed(ctx context.Context, dir string) need {
	tool, _ := catalog.Find("docker")
	n := need{id: tool.ID, name: tool.Name}

	_, err := docker.Connect(ctx)
	switch {
	case err == nil:
		n.text = "ready"
		return n
	case errors.Is(err, docker.ErrNotInstalled):
		n.text = "will be installed, with Compose"
		return n.packages(tool, dir, func() error { return errors.Join(checkDocker(), checkCompose()) })
	case errors.Is(err, docker.ErrNoPermission):
		n.text = "your user will be allowed to use it"
	default:
		n.text = "will be started"
	}

	// it is installed, so only repeat the steps after the install
	n.sudo = !system.IsRoot()
	n.fix = func() error {
		pm, err := system.DetectPackageManager()
		if err != nil {
			return err
		}
		script := tool.RepairScript(pm, system.NeedsSudo(pm))
		if err := system.RunScript(script, system.LogFile(dir, tool.ID), system.PackageLock(dir)); err != nil {
			return err
		}
		return checkDocker()
	}
	return n
}

// checkDocker makes sure docker answers after the install
func checkDocker() error {
	_, err := docker.Connect(context.Background())
	switch {
	case err == nil, errors.Is(err, docker.ErrNoPermission): // works after the next login
		return nil
	case runtime.GOOS == "darwin":
		return errors.New("open Docker Desktop once, then run uma install again")
	case errors.Is(err, docker.ErrNotRunning):
		return errors.New("docker is installed but did not start, start it yourself or restart the machine")
	}
	return err
}

func composeNeed(dir string) need {
	tool := catalog.Compose
	n := need{id: tool.ID, name: tool.Name, text: "ready"}
	if checkCompose() == nil {
		return n
	}
	n.text = "will be installed"
	return n.packages(tool, dir, checkCompose)
}

func checkCompose() error {
	if exec.Command("docker", "compose", "version").Run() != nil {
		return errors.New("docker compose does not answer")
	}
	return nil
}

// librariesNeed lets every Node.js version from uma versions start
func librariesNeed(dir string) need {
	tool := catalog.NodeLibraries
	n := need{id: tool.ID, name: tool.Name, text: "ready"}
	if versions.HasNodeLibraries() {
		return n
	}
	n.text = "will be installed, small systems lack them"
	return n.packages(tool, dir, func() error {
		if !versions.HasNodeLibraries() {
			return errors.New("installed, but the library was not found")
		}
		return nil
	})
}

// packages installs a tool with the package manager, then checks that it works
func (n need) packages(tool catalog.Tool, dir string, check func() error) need {
	pm, err := system.DetectPackageManager()
	n.sudo = err == nil && system.NeedsSudo(pm)
	n.fix = func() error {
		if err != nil {
			return err
		}
		script, err := tool.Script(pm, system.NeedsSudo(pm), catalog.RecordFile(dir, tool.ID))
		if err != nil {
			return err
		}
		if err := system.RunScript(script, system.LogFile(dir, tool.ID), system.PackageLock(dir)); err != nil {
			return err
		}
		return check()
	}
	return n
}

// managerNeed is mise, the program behind uma versions
func managerNeed(dir string) need {
	n := need{id: "versions", name: "Version manager", text: "ready"}
	manager, err := versions.Find()
	if err == nil {
		file, line, err := manager.ShellSetup()
		if err != nil || versions.Active() || versions.HasShellLine(file, line) {
			return n
		}
		n.text = "will add one line to " + file
	} else {
		n.text = "mise, will be downloaded to ~/.local/bin and added to your shell"
	}
	n.fix = func() error { return addManager(dir) }
	return n
}

func addManager(dir string) error {
	log, err := system.OpenLog(system.LogFile(dir, "versions"))
	if err != nil {
		return err
	}
	defer log.Close()

	manager, err := versions.Find()
	if errors.Is(err, versions.ErrNotReady) {
		manager, err = versions.Install(context.Background(), dir, func(percent int) {
			// the screen shows the last line of the log
			fmt.Fprintf(log, "downloading %d%%\n", percent)
		})
	}
	if err != nil {
		return err
	}
	file, line, err := manager.ShellSetup()
	if err != nil || versions.HasShellLine(file, line) {
		return err
	}
	return versions.AddShellLine(file, line)
}
