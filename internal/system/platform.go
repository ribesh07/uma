package system

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
)

// PackageManager is the tool that installs system packages
type PackageManager string

const (
	DNF    PackageManager = "dnf"
	APT    PackageManager = "apt"
	Pacman PackageManager = "pacman"
	Zypper PackageManager = "zypper"
	APK    PackageManager = "apk"
	Brew   PackageManager = "brew"
)

// ErrNoPackageManager means uma cannot install packages on this system
var ErrNoPackageManager = errors.New("no supported package manager found (dnf, apt, pacman, zypper, apk or brew)")

// folders that hold servers but are often missing from a user's PATH
var extraBinDirs = []string{"/usr/sbin", "/usr/libexec", "/usr/local/bin", "/opt/homebrew/bin"}

// DetectPackageManager finds the first supported package manager
func DetectPackageManager() (PackageManager, error) {
	managers := []struct {
		binary string
		name   PackageManager
	}{{"dnf", DNF}, {"apt-get", APT}, {"pacman", Pacman}, {"zypper", Zypper}, {"apk", APK}, {"brew", Brew}}

	for _, m := range managers {
		if _, err := exec.LookPath(m.binary); err == nil {
			return m.name, nil
		}
	}
	return "", ErrNoPackageManager
}

// HasBinary checks PATH first, then the extra server folders
func HasBinary(name string) bool {
	if _, err := exec.LookPath(name); err == nil {
		return true
	}
	for _, dir := range extraBinDirs {
		info, err := os.Stat(filepath.Join(dir, name))
		if err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return true
		}
	}
	return false
}

// IsRoot tells if uma runs as the root user
func IsRoot() bool {
	return os.Geteuid() == 0
}

// NeedsSudo tells if this package manager must run with sudo
func NeedsSudo(pm PackageManager) bool {
	return pm != Brew && !IsRoot()
}
