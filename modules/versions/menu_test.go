package versions

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/ribesh07/uma/internal/versions"
)

func opened() menu {
	m := newMenu(&versions.Manager{}, "")
	m.open = true
	m.installed["node"] = []versions.Version{{Version: "22.1.0", Installed: true, Active: true}}
	m.available["node"] = []string{"24.2.0", "24.1.0", "22.1.0"}
	return m
}

func press(m menu, text string) (menu, tea.Cmd) {
	next, cmd := m.Update(tea.KeyPressMsg{Code: rune(text[0]), Text: text})
	return next.(menu), cmd
}

func TestInstalledVersionsComeFirstAndOnce(t *testing.T) {
	m := opened()
	if want := []string{"22.1.0", "24.2.0", "24.1.0"}; !slices.Equal(m.rows(), want) {
		t.Errorf("rows = %v, want %v", m.rows(), want)
	}
	m.filter.SetValue("24.1")
	if want := []string{"24.1.0"}; !slices.Equal(m.rows(), want) {
		t.Errorf("filtered rows = %v, want %v", m.rows(), want)
	}
}

func TestRemoveAsksFirst(t *testing.T) {
	m, cmd := press(opened(), "x")
	if m.removing != "22.1.0" || cmd != nil {
		t.Fatalf("removing = %q", m.removing)
	}
	if m, cmd = press(m, "n"); cmd != nil || m.busy != "" {
		t.Error("n still removed it")
	}
}

func TestOnlyOneChangeAtATime(t *testing.T) {
	m := opened()
	m.busy = "installing Node.js 24.2.0"
	next, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd != nil || next.(menu).message == "" {
		t.Error("a second install was started")
	}
}
