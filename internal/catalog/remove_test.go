package catalog

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ribesh07/uma/internal/system"
)

// runRecord runs the record lines with a fake package list instead of the real one
func runRecord(t *testing.T, record, list, wanted, after string) {
	t.Helper()
	lines := recordLines(system.APK, wanted, record)
	for i, line := range lines {
		if strings.HasPrefix(line, "installed()") {
			lines[i] = "installed() { cat " + quote(list) + "; }"
		}
	}
	script := strings.Join(append(append([]string{"set -e"}, lines...), after), "\n")
	_ = exec.Command("sh", "-c", script).Run()
}

func TestOnlyNewPackagesAreRecorded(t *testing.T) {
	dir := t.TempDir()
	list, record := filepath.Join(dir, "list"), filepath.Join(dir, "it's", "node")
	if err := os.MkdirAll(filepath.Dir(record), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(text string) {
		if err := os.WriteFile(list, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	read := func() string {
		data, _ := os.ReadFile(record + ".packages")
		return string(data)
	}

	// npm was here before uma, the install fails after the packages were added
	write("npm\n")
	runRecord(t, record, list, "nodejs npm", "echo nodejs >> "+quote(list)+"; false")
	if got := read(); got != "nodejs\n" {
		t.Fatalf("recorded %q, want only nodejs", got)
	}

	// the second try finds both installed and must not forget nodejs
	runRecord(t, record, list, "nodejs npm", "true")
	if got := read(); got != "nodejs\n" {
		t.Errorf("after a second run recorded %q, want only nodejs", got)
	}
}

func TestRecordSurvivesKilledInstall(t *testing.T) {
	dir := t.TempDir()
	list, record := filepath.Join(dir, "list"), filepath.Join(dir, "node")
	_ = os.WriteFile(list, []byte("vim\n"), 0o600)

	// killed with no chance to run the trap, after the package was added
	runRecord(t, record, list, "nodejs", "echo nodejs >> "+quote(list)+"; kill -9 $$")
	runRecord(t, record, list, "nodejs", "true")
	data, _ := os.ReadFile(record + ".packages")
	if string(data) != "nodejs\n" {
		t.Errorf("recorded %q, want nodejs", data)
	}
}

func TestPreviewNeverRemoves(t *testing.T) {
	dry := map[system.PackageManager]string{
		system.DNF: "--assumeno", system.APT: "--simulate", system.Pacman: "--print",
		system.Zypper: "--dry-run", system.APK: "--simulate", system.Brew: "echo",
	}
	for _, pm := range managers {
		if args := RemoveArgs(pm, []string{"x"}, true); !slices.Contains(args, dry[pm]) {
			t.Errorf("%s preview has no %s: %v", pm, dry[pm], args)
		}
	}
}

func TestLeftoversOnlyTakesWhatCameWithUma(t *testing.T) {
	simulation := "Reading...\nRemv default-jdk [1]\nRemv openjdk-21-jdk:amd64 [2]\nRemv old-orphan [3]\n0 upgraded, 3 to remove"
	got := leftovers(simulation, []string{"default-jdk", "openjdk-21-jdk"}, []string{"default-jdk"})
	if want := []string{"openjdk-21-jdk"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
