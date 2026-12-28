package services

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/ribesh07/uma/external"
)

func press(m panel, keys ...string) (panel, tea.Cmd) {
	var cmd tea.Cmd
	for _, k := range keys {
		msg := tea.KeyPressMsg{Code: rune(k[0]), Text: k}
		if k == "enter" {
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		}
		var next tea.Model
		next, cmd = m.Update(msg)
		m = next.(panel)
	}
	return m, cmd
}

// opened is the detail screen of PostgreSQL
func opened(container, volume bool) panel {
	m := newPanel("x", &external.Manager{}, external.All, false, "")
	m.status["postgres"] = external.Status{Service: external.All[0], Exists: container}
	m, _ = press(m, "enter")
	next, _ := m.Update(volumeMsg{id: "postgres", loaded: true, exists: volume, size: "48MB"})
	return next.(panel)
}

// to moves the cursor to an action
func to(t *testing.T, m panel, action string) panel {
	t.Helper()
	for i, c := range m.choices(external.All[0], m.status["postgres"]) {
		if c.id == action {
			m.detail.row = i
			return m
		}
	}
	t.Fatalf("no %q in the list", action)
	return m
}

func TestDetailShowsVolumeAndDelete(t *testing.T) {
	text := opened(true, true).detailView()
	for _, want := range []string{"uma-postgres-data", "48MB", "Delete service", "Delete service and volume"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is not shown", want)
		}
	}
	if text := opened(false, true).detailView(); strings.Contains(text, "Delete service") || !strings.Contains(text, "Delete volume") {
		t.Error("without a container only the volume can be deleted")
	}
	if text := opened(false, false).detailView(); strings.Contains(text, "Delete") {
		t.Error("nothing is left to delete")
	}
}

func TestDeleteAsksFirst(t *testing.T) {
	for _, action := range []string{actDelete, actDeleteVolume} {
		m, cmd := press(to(t, opened(true, true), action), "enter")
		if cmd != nil || m.detail.confirm != action {
			t.Fatalf("%s did not ask", action)
		}
		if again, cmd := press(m, "enter"); cmd != nil || again.detail.confirm != "" || len(again.busy) > 0 {
			t.Errorf("%s: enter twice must not delete", action)
		}
		if m, cmd := press(m, "y"); cmd == nil || m.busy["postgres"] != "removing" {
			t.Errorf("%s: y did not delete", action)
		}
	}
}
