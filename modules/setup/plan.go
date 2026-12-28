package setup

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/ribesh07/uma/external"
	"github.com/ribesh07/uma/internal/catalog"
	"github.com/ribesh07/uma/internal/docker"
	"github.com/ribesh07/uma/internal/installer"
	"github.com/ribesh07/uma/internal/system"
	"github.com/ribesh07/uma/internal/ui"
)

// choice is a selected tool and where it goes
type choice struct {
	tool     catalog.Tool
	inDocker bool
}

// plan is everything needed to install the choices
type plan struct {
	pm      system.PackageManager
	dir     string // uma state folder
	choices []choice
	left    map[string]installer.Entry // unfinished tools from the last run
}

func toolIDs() string {
	var ids []string
	for _, t := range catalog.All {
		ids = append(ids, t.ID)
	}
	return strings.Join(ids, ", ")
}

// parseTools turns --tools into choices
func parseTools(ids []string, pm system.PackageManager, onSystem bool) ([]choice, error) {
	var choices []choice
	seen := map[string]bool{}
	for _, id := range ids {
		id = strings.ToLower(strings.TrimSpace(id))
		tool, ok := catalog.Find(id)
		if !ok {
			return nil, fmt.Errorf("unknown tool %q, choose from: %s", id, toolIDs())
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		inDocker := tool.Service != "" && !onSystem
		if tool.Service != "" && onSystem && !tool.OnSystem(pm) {
			return nil, fmt.Errorf("%s can only run in Docker here, remove --system", tool.Name)
		}
		choices = append(choices, choice{tool: tool, inDocker: inDocker})
	}
	return choices, nil
}

// addDocker adds Docker when a container needs it and it is missing
func addDocker(choices []choice) []choice {
	need := false
	for _, c := range choices {
		if c.tool.ID == installer.DockerID {
			return choices
		}
		need = need || c.inDocker
	}
	tool, _ := catalog.Find(installer.DockerID)
	if need && !tool.Installed() {
		return append([]choice{{tool: tool}}, choices...)
	}
	return choices
}

func (p plan) usesPackages() bool {
	for _, c := range p.choices {
		if !c.inDocker {
			return true
		}
	}
	return false
}

// skips tells if the installer will leave this tool alone
func (p plan) skips(tool catalog.Tool) bool {
	return tool.Installed() && !p.left[tool.ID].CutOff()
}

// needsSudo is true when at least one system package must be installed
func (p plan) needsSudo() bool {
	if !system.NeedsSudo(p.pm) {
		return false
	}
	for _, c := range p.choices {
		if !c.inDocker && !p.skips(c.tool) {
			return true
		}
	}
	return false
}

func (p plan) logFile(id string) string {
	return system.LogFile(p.dir, id)
}

// jobs turns choices into work for the installer
func (p plan) jobs() []installer.Job {
	var jobs []installer.Job
	for _, c := range p.choices {
		job := installer.Job{ID: c.tool.ID, Name: c.tool.Name, InDocker: c.inDocker}
		if c.inDocker {
			// starting a service twice is safe, so always run it
			job.Installed = func() bool { return false }
			job.Run = func() error { return p.startService(c.tool) }
		} else {
			job.Installed = c.tool.Installed
			job.Run = func() error { return p.installPackage(c.tool) }
		}
		jobs = append(jobs, job)
	}
	return jobs
}

func (p plan) installPackage(tool catalog.Tool) error {
	script, err := tool.Script(p.pm, system.NeedsSudo(p.pm), catalog.RecordFile(p.dir, tool.ID))
	if err != nil {
		return err
	}
	if err := system.RunScript(script, p.logFile(tool.ID), system.PackageLock(p.dir)); err != nil {
		return err
	}
	if !tool.Installed() {
		return errors.New("the package was installed but its command was not found")
	}
	return nil
}

func (p plan) startService(tool catalog.Tool) error {
	service, ok := external.Find(tool.Service)
	if !ok {
		return fmt.Errorf("unknown service %s", tool.Service)
	}
	log, err := system.OpenLog(p.logFile(tool.ID))
	if err != nil {
		return err
	}
	defer log.Close()

	// no cancel here: a step that started always finishes
	ctx := context.Background()
	client, err := docker.ConnectWithSudo(ctx)
	if err != nil {
		return err
	}
	manager := &external.Manager{Docker: client}
	return manager.Start(ctx, service, log)
}

// print shows the plan without running it
func (p plan) print() error {
	for _, c := range p.choices {
		if c.inDocker {
			service, _ := external.Find(c.tool.Service)
			fmt.Printf("# %s: run %s in Docker\n\n", c.tool.Name, service.Image)
			continue
		}
		if p.skips(c.tool) {
			fmt.Printf("# %s: already installed, will be skipped\n\n", c.tool.Name)
			continue
		}
		script, err := c.tool.Script(p.pm, system.NeedsSudo(p.pm), "")
		if err != nil {
			return err
		}
		fmt.Printf("# %s\n%s\n", c.tool.Name, script)
	}
	return nil
}

// summary prints the result and what to do next
func (p plan) summary(rows []Row) error {
	details := map[string]string{}
	for i, r := range rows {
		if r.Status == installer.Done {
			details[r.ID] = address(p.choices[i])
		}
	}
	return Report(rows, details, p.logFile, "uma init")
}

// Report prints how every job ended. again is the command that continues.
func Report(rows []Row, details map[string]string, logFile func(string) string, again string) error {
	failed, left := 0, 0
	lipgloss.Println()
	for _, r := range rows {
		switch r.Status {
		case installer.Failed:
			failed++
			lipgloss.Printf("  %s %s: %s\n", ui.Bad.Render("✗"), r.Name, ui.OneLine(r.Err.Error()))
			if line := system.LastLine(logFile(r.ID)); line != "" {
				lipgloss.Printf("    %s\n", ui.Dim.Render(ui.OneLine(line)))
			}
			lipgloss.Printf("    log: %s\n", logFile(r.ID))
		case installer.Pending:
			left++
			lipgloss.Printf("  %s %s: not started\n", ui.Dim.Render("·"), r.Name)
		case installer.Running:
			left++
			lipgloss.Printf("  %s %s: still finishing in the background, log: %s\n", ui.Warn.Render("…"), r.Name, logFile(r.ID))
		case installer.Skipped:
			lipgloss.Printf("  %s %s: already installed\n", ui.Good.Render("✓"), r.Name)
		default:
			lipgloss.Printf("  %s %s%s\n", ui.Good.Render("✓"), r.Name, details[r.ID])
		}
	}
	lipgloss.Println()

	for _, r := range rows {
		if r.ID == installer.DockerID && r.Status == installer.Done && !system.IsRoot() {
			lipgloss.Println("Log out and in again to use docker without sudo.")
		}
	}
	if failed+left == 0 {
		return nil
	}
	lipgloss.Printf("Run %s again to continue, finished tools are skipped.\n", again)
	if failed > 0 {
		return fmt.Errorf("%d of %d tools failed", failed, len(rows))
	}
	return nil
}

// address shows how to connect to a new database
func address(c choice) string {
	if !c.inDocker {
		return ""
	}
	ctx := context.Background()
	client, err := docker.ConnectWithSudo(ctx)
	if err != nil {
		return ""
	}
	service, _ := external.Find(c.tool.Service)
	status, err := (&external.Manager{Docker: client}).Status(ctx, service)
	if err != nil || !status.Running {
		return ""
	}
	return "  " + status.Address()
}
