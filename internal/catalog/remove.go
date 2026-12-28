package catalog

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ribesh07/uma/internal/system"
)

// RecordFile is the prefix of the files that note what uma installed
func RecordFile(stateDir, id string) string {
	return filepath.Join(stateDir, "installed", id)
}

// recordLines note which packages are new, so uninstall never removes
// something that was there before uma.
func recordLines(pm system.PackageManager, packages, record string) []string {
	// installed lists every package, owners gives the real names of the wanted ones
	installed, owners := "", ""
	switch pm {
	case system.DNF, system.Zypper:
		// java-devel and friends are aliases, rpm knows the package behind them
		installed = `rpm -qa --qf '%{NAME}\n'`
		owners = `rpm -q --whatprovides --qf '%{NAME}\n' "$@" | grep -v ' '`
	case system.APT:
		installed = `dpkg-query -W -f '${db:Status-Abbrev} ${Package}\n' | sed -n 's/^ii *//p'`
		owners = `printf '%s\n' "$@"`
	case system.Pacman:
		installed, owners = "pacman -Qq", `pacman -Qq "$@"`
	case system.APK:
		// world is the list of packages someone asked for
		installed, owners = `sed 's/[<>=~@].*//' /etc/apk/world`, `printf '%s\n' "$@"`
	default:
		installed, owners = "brew list -1", `printf '%s\n' "$@" | grep -v '^--'`
	}
	lines := []string{
		"record=" + quote(record),
		"installed() { " + installed + "; }",
		"owners() { " + owners + "; }",
		// a list from a run that was killed is still the right one
		`[ -e "$record.before" ] || { installed >"$record.tmp"; mv "$record.tmp" "$record.before"; }`,
		"save_record() {",
		`  owners ` + packages + ` 2>/dev/null | grep -vxF -f "$record.before" >>"$record.packages" || true`,
	}
	if pm == system.APT {
		// everything that came along, see WithLeftovers
		lines = append(lines, `  installed | grep -vxF -f "$record.before" >>"$record.new" || true`)
	}
	return append(lines,
		`  rm -f "$record.before"`,
		"}",
		// also runs when the install fails half way
		"trap save_record EXIT",
	)
}

// WithLeftovers adds the dependencies that nothing needs after the removal.
// Only apt needs this. Its --auto-remove would also take old leftovers that
// have nothing to do with uma, so keep only what came with these tools.
func WithLeftovers(pm system.PackageManager, stateDir string, ids, packages []string) []string {
	if pm != system.APT || len(packages) == 0 {
		return packages
	}
	var came []string
	for _, id := range ids {
		data, _ := os.ReadFile(RecordFile(stateDir, id) + ".new")
		came = append(came, strings.Fields(string(data))...)
	}
	args := append([]string{"remove", "--simulate", "--auto-remove"}, packages...)
	out, err := exec.Command("apt-get", args...).Output()
	if err != nil {
		return packages
	}
	return append(slices.Clone(packages), leftovers(string(out), came, packages)...)
}

// leftovers reads lines like "Remv libnss3 [2:3.110-1]"
func leftovers(simulation string, came, packages []string) []string {
	var out []string
	for _, line := range strings.Split(simulation, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "Remv" {
			continue
		}
		name, _, _ := strings.Cut(fields[1], ":")
		if slices.Contains(came, name) && !slices.Contains(packages, name) {
			out = append(out, name)
		}
	}
	return out
}

// quote makes text safe inside a shell script
func quote(text string) string {
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'"
}

// Recorded returns the packages uma installed for a tool that are still there
func Recorded(pm system.PackageManager, stateDir, id string) []string {
	data, err := os.ReadFile(RecordFile(stateDir, id) + ".packages")
	if err != nil {
		return nil
	}
	names := strings.Fields(string(data))
	slices.Sort(names)
	return slices.DeleteFunc(slices.Compact(names), func(name string) bool {
		return !packageInstalled(pm, name)
	})
}

// ForgetRecord is called after the packages were removed
func ForgetRecord(stateDir, id string) error {
	if err := os.Remove(RecordFile(stateDir, id) + ".new"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.Remove(RecordFile(stateDir, id) + ".packages")
}

func packageInstalled(pm system.PackageManager, name string) bool {
	switch pm {
	case system.DNF, system.Zypper:
		return exec.Command("rpm", "-q", name).Run() == nil
	case system.APT:
		out, err := exec.Command("dpkg-query", "-W", "-f", "${db:Status-Abbrev}", name).Output()
		return err == nil && strings.HasPrefix(string(out), "ii")
	case system.Pacman:
		return exec.Command("pacman", "-Qq", name).Run() == nil
	case system.APK:
		return exec.Command("apk", "info", "-e", name).Run() == nil
	default:
		return exec.Command("brew", "list", name).Run() == nil
	}
}

// RemoveArgs is the command that removes packages.
// With preview it only prints what would be removed.
func RemoveArgs(pm system.PackageManager, packages []string, preview bool) []string {
	var real, dry []string
	switch pm {
	case system.DNF:
		real, dry = []string{"dnf", "remove", "-y"}, []string{"dnf", "remove", "--assumeno"}
	case system.APT:
		real = []string{"env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "-o", "DPkg::Lock::Timeout=300", "remove", "-y"}
		dry = []string{"apt-get", "remove", "--simulate"}
	case system.Pacman:
		real, dry = []string{"pacman", "-Rs", "--noconfirm"}, []string{"pacman", "-Rs", "--print"}
	case system.Zypper:
		real = []string{"env", "ZYPP_LOCK_TIMEOUT=300", "zypper", "--non-interactive", "remove", "--clean-deps"}
		dry = []string{"zypper", "--non-interactive", "remove", "--clean-deps", "--dry-run"}
	case system.APK:
		real, dry = []string{"apk", "del", "--wait", "300"}, []string{"apk", "del", "--simulate"}
	default:
		// brew has no preview, and it refuses when another formula needs the package
		real, dry = []string{"brew", "uninstall"}, []string{"echo", "brew uninstall"}
	}
	if preview {
		real = dry
	}
	if system.NeedsSudo(pm) {
		real = append([]string{"sudo", "-n"}, real...)
	}
	return append(real, packages...)
}
