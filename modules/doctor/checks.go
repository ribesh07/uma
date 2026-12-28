package doctor

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/ribesh07/uma/external"
	"github.com/ribesh07/uma/internal/catalog"
	"github.com/ribesh07/uma/internal/docker"
	"github.com/ribesh07/uma/internal/installer"
	"github.com/ribesh07/uma/internal/system"
	"github.com/ribesh07/uma/internal/ui"
	"github.com/ribesh07/uma/internal/versions"
)

type level int

const (
	info level = iota // nothing to judge, like a tool you do not use
	good
	warn
	bad
)

// result is one line of the report
type result struct {
	level level
	name  string
	text  string
	fix   string
}

// check reads something and never changes it
type check func(context.Context) []result

type group struct {
	name   string
	checks []check
}

// groups is the whole report. Add new checks here.
func groups() []group {
	var tools []check
	for _, tool := range catalog.All {
		if tool.Version != "" {
			tools = append(tools, func(ctx context.Context) []result { return checkTool(ctx, tool) })
		}
	}
	return []group{
		{"System", []check{checkSystem, checkUma, checkSudo, checkDisk, checkNetwork, checkSetup}},
		{"Docker", []check{checkDocker}},
		{"Tools", append(tools, checkVersionManagers)},
	}
}

func one(l level, name, text, fix string) []result {
	return []result{{level: l, name: name, text: text, fix: fix}}
}

func checkSystem(context.Context) []result {
	text := system.OSName() + ", " + runtime.GOARCH
	pm, err := system.DetectPackageManager()
	if err != nil {
		return one(warn, "System", text, "uma init can only add Docker databases here: "+err.Error())
	}
	return one(good, "System", text+", "+string(pm), "")
}

// checkUma finds other programs named uma that hide this one
func checkUma(context.Context) []result {
	found := inPath("uma")
	if len(found) > 1 {
		return one(warn, "uma", "found more than once: "+strings.Join(found, ", "), "the first one is used, delete the others")
	}
	if len(found) == 0 {
		return one(warn, "uma", "not in your PATH", "sudo install bin/uma /usr/local/bin/uma")
	}
	return one(good, "uma", found[0], "")
}

// inPath returns every different file with this name in PATH
func inPath(name string) []string {
	var found []string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		path, err := exec.LookPath(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		// /bin is often a link to /usr/bin
		if real, err := filepath.EvalSymlinks(path); err == nil {
			path = real
		}
		if !slices.Contains(found, path) {
			found = append(found, path)
		}
	}
	return found
}

func checkSudo(context.Context) []result {
	pm, err := system.DetectPackageManager()
	if err != nil || !system.NeedsSudo(pm) {
		return nil
	}
	if !system.HasBinary("sudo") {
		return one(bad, "sudo", "not installed", "install sudo, or run uma init as root")
	}
	return one(good, "sudo", "installed", "")
}

func checkDisk(context.Context) []result {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	free, err := system.FreeSpace(home)
	if err != nil {
		return nil
	}
	gb := float64(free) / 1e9
	text := fmt.Sprintf("%.0f GB free", gb)
	switch {
	case gb < 1:
		return one(bad, "Disk", fmt.Sprintf("%.1f GB free", gb), "installs will fail, free some space first")
	case gb < 5:
		return one(warn, "Disk", text, "images and languages need a few GB")
	}
	return one(good, "Disk", text, "")
}

// checkNetwork connects to the places uma downloads from
func checkNetwork(ctx context.Context) []result {
	dialer := net.Dialer{Timeout: 5 * time.Second}
	var failed []string
	for _, host := range []string{"registry-1.docker.io", "github.com"} {
		conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, "443"))
		if err != nil {
			failed = append(failed, host)
			continue
		}
		conn.Close()
	}
	if len(failed) > 0 {
		return one(bad, "Internet", "cannot reach "+strings.Join(failed, " and "), "check your connection or proxy")
	}
	return one(good, "Internet", "connected", "")
}

// checkSetup looks for an install that was stopped half way
func checkSetup(context.Context) []result {
	dir, err := system.StateDir()
	if err != nil {
		return one(bad, "Setup", err.Error(), "")
	}
	store, err := installer.OpenStore(filepath.Join(dir, "setup.json"))
	if err != nil {
		return one(bad, "Setup", err.Error(), "")
	}
	var left []string
	for id := range store.Unfinished() {
		left = append(left, id)
	}
	if len(left) == 0 {
		return nil
	}
	slices.Sort(left)
	return one(warn, "Setup", "unfinished: "+strings.Join(left, ", "), "run uma init to continue")
}

func checkDocker(ctx context.Context) []result {
	client, err := docker.Connect(ctx)
	switch {
	case errors.Is(err, docker.ErrNotInstalled):
		return one(warn, "Docker", "not installed", "uma install")
	case errors.Is(err, docker.ErrNoPermission):
		return one(bad, "Docker", "your user is not allowed to use it yet", "log out and in again, or run: newgrp docker")
	case err != nil:
		return one(bad, "Docker", "not running", "uma install, or: sudo systemctl start docker")
	}

	out := one(good, "Docker", "running", "")
	if version, err := client.ComposeVersion(ctx); err != nil {
		out = append(out, result{warn, "Compose", "not installed", "uma install"})
	} else {
		out = append(out, result{good, "Compose", version, ""})
	}
	return append(out, checkServices(ctx, client)...)
}

// checkServices shows which uma services run
func checkServices(ctx context.Context, client *docker.Client) []result {
	manager := &external.Manager{Docker: client}
	var running []string
	var out []result
	for _, s := range external.All {
		status, err := manager.Status(ctx, s)
		if err != nil {
			out = append(out, result{warn, s.Name, ui.OneLine(err.Error()), ""})
		}
		if status.Running {
			running = append(running, s.Name)
		}
	}
	text := "none running"
	if len(running) > 0 {
		text = strings.Join(running, ", ") + " running"
	}
	return append(out, result{good, "Services", text, ""})
}

var versionNumber = regexp.MustCompile(`\d+(\.\d+)+`)

// checkTool asks a tool for its version
func checkTool(ctx context.Context, tool catalog.Tool) []result {
	command := strings.Fields(tool.Version)
	if !system.HasBinary(command[0]) {
		return one(info, tool.Name, ui.Dim.Render("not installed"), "")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, command[0], command[1:]...).CombinedOutput()
	version := versionNumber.FindString(string(out))
	if err != nil || version == "" {
		return one(bad, tool.Name, "installed but does not start", "try it yourself: "+tool.Version)
	}
	return one(good, tool.Name, version, "")
}

// checkVersionManagers warns when two managers fight over one language
func checkVersionManagers(ctx context.Context) []result {
	manager, err := versions.Find()
	if err != nil {
		return nil
	}
	installed, err := manager.Installed(ctx)
	if err != nil {
		return one(warn, "uma versions", ui.OneLine(err.Error()), "")
	}
	var out []result
	if !versions.Active() {
		out = append(out, result{warn, "uma versions", "ready, but not active in this terminal", "open a new terminal, or run: uma versions setup"})
	}
	for _, lang := range versions.Languages {
		if other := lang.OtherManager(); other != "" && len(installed[lang.ID]) > 0 {
			out = append(out, result{warn, lang.Name, "managed by both uma versions and " + other, "keep only one, the first in PATH wins"})
		}
	}
	return out
}
