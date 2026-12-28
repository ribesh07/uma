package catalog

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/ribesh07/uma/external"
	"github.com/ribesh07/uma/internal/system"
)

var managers = []system.PackageManager{system.DNF, system.APT, system.Pacman, system.Zypper, system.APK, system.Brew}

func TestToolsAreComplete(t *testing.T) {
	seen := map[string]bool{}
	for _, tool := range All {
		if seen[tool.ID] {
			t.Errorf("%s is listed twice", tool.ID)
		}
		seen[tool.ID] = true
		if len(tool.Bins) == 0 {
			t.Errorf("%s has no binary to check", tool.ID)
		}
		if tool.Service != "" {
			if _, ok := external.Find(tool.Service); !ok {
				t.Errorf("%s uses unknown service %s", tool.ID, tool.Service)
			}
			continue
		}
		for _, pm := range managers {
			if !tool.OnSystem(pm) {
				t.Errorf("%s has no recipe for %s", tool.ID, pm)
			}
		}
	}
}

// sh -n reads the script without running it
func TestScriptsAreValidShell(t *testing.T) {
	for _, tool := range All {
		for pm := range tool.Recipes {
			script, err := tool.Script(pm, true, "/tmp/it's here/x")
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("sh", "-n")
			cmd.Stdin = strings.NewReader(script)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("%s on %s: %v\n%s", tool.ID, pm, err, out)
			}
		}
	}
}

func TestSudoOnlyWhenAsked(t *testing.T) {
	node, _ := Find("node")
	with, _ := node.Script(system.DNF, true, "")
	without, _ := node.Script(system.DNF, false, "")
	if !strings.Contains(with, `SUDO="sudo -n"`) || !strings.Contains(without, `SUDO=""`) {
		t.Errorf("wrong sudo prefix:\n%s\n%s", with, without)
	}
}
