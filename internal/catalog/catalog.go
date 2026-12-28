package catalog

import (
	"fmt"
	"strings"

	"github.com/ribesh07/uma/internal/system"
)

// Group names, in the order they are shown
const (
	Languages = "Languages"
	Tools     = "Tools"
	Databases = "Databases"
)

// Recipe says how to install a tool with one package manager
type Recipe struct {
	Before   []string // shell lines that prepare the install
	Packages []string
	After    []string // extra shell lines, must be safe to run twice
}

// Tool is one row in the uma init list
type Tool struct {
	ID      string
	Name    string
	Group   string
	Note    string
	Bins    []string // any one of these means it is installed
	Recipes map[system.PackageManager]Recipe
	Version string // command that prints the version
	Service string // external service id, empty when it has no Docker version
}

// Find returns the tool with this id
func Find(id string) (Tool, bool) {
	for _, t := range All {
		if t.ID == id {
			return t, true
		}
	}
	return Tool{}, false
}

// Installed tells if the tool is already on the system
func (t Tool) Installed() bool {
	for _, bin := range t.Bins {
		if system.HasBinary(bin) {
			return true
		}
	}
	return false
}

// OnSystem tells if this package manager can install the tool
func (t Tool) OnSystem(pm system.PackageManager) bool {
	_, ok := t.Recipes[pm]
	return ok
}

// Script builds the shell script that installs the tool.
// record is a file prefix where new packages are noted, empty to note nothing.
func (t Tool) Script(pm system.PackageManager, sudo bool, record string) (string, error) {
	recipe, ok := t.Recipes[pm]
	if !ok {
		return "", fmt.Errorf("%s cannot be installed with %s", t.Name, pm)
	}

	lines := scriptHead(sudo)
	packages := strings.Join(recipe.Packages, " ")
	lines = append(lines, prepareLines(pm)...)
	lines = append(lines, recipe.Before...)
	if record != "" {
		lines = append(lines, recordLines(pm, packages, record)...)
	}
	lines = append(lines, installLine(pm, packages))
	lines = append(lines, recipe.After...)
	return strings.Join(lines, "\n") + "\n", nil
}

// RepairScript only repeats the steps after the install, like starting the server
func (t Tool) RepairScript(pm system.PackageManager, sudo bool) string {
	return strings.Join(append(scriptHead(sudo), t.Recipes[pm].After...), "\n") + "\n"
}

// scriptHead is the start of every script
func scriptHead(sudo bool) []string {
	prefix := ""
	if sudo {
		// -n never waits for a password in the background
		prefix = "sudo -n"
	}

	return []string{
		"set -e",
		`SUDO="` + prefix + `"`,
		// start a server now and on every boot, with systemd or OpenRC
		// containers and WSL may have neither, then nothing is started
		`enable() {`,
		`  if [ -d /run/systemd/system ]; then $SUDO systemctl enable --now "$1"`,
		`  elif [ -d /run/openrc ]; then $SUDO rc-update add "$1" default; $SUDO rc-service "$1" start; fi`,
		`}`,
	}
}

// prepareLines get the package manager ready
func prepareLines(pm system.PackageManager) []string {
	if pm != system.APT {
		return nil
	}
	return []string{
		// repair a cut off install, if apt is busy the install below waits for it
		"$SUDO dpkg --configure -a || true",
		// refresh the package list at most once an hour
		"find /var/lib/apt/lists -maxdepth 1 -name '*InRelease' -mmin -60 2>/dev/null | grep -q . || $SUDO apt-get update",
	}
}

// installLine is the command that installs a list of packages
func installLine(pm system.PackageManager, packages string) string {
	switch pm {
	case system.DNF:
		return "$SUDO dnf install -y " + packages
	case system.APT:
		return "$SUDO env DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=300 install -y " + packages
	case system.Pacman:
		return "$SUDO pacman -S --needed --noconfirm " + packages
	case system.Zypper:
		return "$SUDO env ZYPP_LOCK_TIMEOUT=300 zypper --non-interactive install " + packages
	case system.APK:
		return "$SUDO apk add --wait 300 " + packages
	default:
		return "brew install " + packages
	}
}
