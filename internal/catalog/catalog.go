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

// Script builds the shell script that installs the tool
func (t Tool) Script(pm system.PackageManager, sudo bool) (string, error) {
	recipe, ok := t.Recipes[pm]
	if !ok {
		return "", fmt.Errorf("%s cannot be installed with %s", t.Name, pm)
	}

	prefix := ""
	if sudo {
		// -n never waits for a password in the background
		prefix = "sudo -n"
	}

	lines := []string{
		"set -e",
		`SUDO="` + prefix + `"`,
		// start a server now and on every boot, with systemd or OpenRC
		// containers and WSL may have neither, then nothing is started
		`enable() {`,
		`  if [ -d /run/systemd/system ]; then $SUDO systemctl enable --now "$1"`,
		`  elif [ -d /run/openrc ]; then $SUDO rc-update add "$1" default; $SUDO rc-service "$1" start; fi`,
		`}`,
	}
	lines = append(lines, recipe.Before...)
	lines = append(lines, installLines(pm, strings.Join(recipe.Packages, " "))...)
	lines = append(lines, recipe.After...)
	return strings.Join(lines, "\n") + "\n", nil
}

// installLines are the package manager commands for a list of packages
func installLines(pm system.PackageManager, packages string) []string {
	switch pm {
	case system.DNF:
		return []string{"$SUDO dnf install -y " + packages}
	case system.APT:
		return []string{
			"export DEBIAN_FRONTEND=noninteractive",
			// repair a cut off install, if apt is busy the install below waits for it
			"$SUDO dpkg --configure -a || true",
			// refresh the package list at most once an hour
			"find /var/lib/apt/lists -maxdepth 1 -name '*InRelease' -mmin -60 2>/dev/null | grep -q . || $SUDO apt-get update",
			"$SUDO env DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=300 install -y " + packages,
		}
	case system.Pacman:
		return []string{"$SUDO pacman -S --needed --noconfirm " + packages}
	case system.Zypper:
		return []string{"$SUDO env ZYPP_LOCK_TIMEOUT=300 zypper --non-interactive install " + packages}
	case system.APK:
		return []string{"$SUDO apk add --wait 300 " + packages}
	default:
		return []string{"brew install " + packages}
	}
}
