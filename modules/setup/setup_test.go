package setup

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/ribesh07/uma/internal/installer"
	"github.com/ribesh07/uma/internal/system"
)

func key(name string) tea.KeyPressMsg {
	switch name {
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	}
	return tea.KeyPressMsg{Code: rune(name[0]), Text: name}
}

func press(m tea.Model, names ...string) tea.Model {
	for _, name := range names {
		m, _ = m.Update(key(name))
	}
	return m
}

func TestPickerSelectsAndAccepts(t *testing.T) {
	m := press(newPicker(system.DNF, nil, false), "enter").(picker)
	if m.accepted {
		t.Fatal("accepted an empty selection")
	}
	m = press(m, "space", "j", "space", "enter").(picker)
	got := m.selection()
	if !m.accepted || len(got) != 2 || got[0].tool.ID != "node" || got[1].tool.ID != "python" {
		t.Errorf("accepted=%v selection=%v", m.accepted, got)
	}
}

func TestPickerSwitchesDatabaseMode(t *testing.T) {
	m := newPicker(system.DNF, nil, false)
	for m.options[m.cursor].tool.ID != "postgres" {
		m = press(m, "j").(picker)
	}
	m = press(m, "space", "m").(picker)
	if got := m.selection(); len(got) != 1 || got[0].inDocker {
		t.Errorf("postgres should be on the system: %+v", got)
	}
}

func TestPickerResumesLastRun(t *testing.T) {
	left := map[string]installer.Entry{"redis": {Status: installer.Failed, InDocker: false}}
	got := newPicker(system.DNF, left, false).selection()
	if len(got) != 1 || got[0].tool.ID != "redis" || got[0].inDocker {
		t.Errorf("selection = %+v, want redis on the system", got)
	}
}

func TestPickerFitsSmallScreens(t *testing.T) {
	m, _ := newPicker(system.DNF, nil, false).Update(tea.WindowSizeMsg{Width: 40, Height: 12})
	for range 13 {
		m = press(m, "j")
	}
	text := m.View().Content
	if lines := strings.Count(text, "\n") + 1; lines > 12 {
		t.Errorf("%d lines on a 12 line screen", lines)
	}
	if !strings.Contains(text, "MongoDB") {
		t.Error("the row under the cursor is not visible")
	}
}

func TestParseTools(t *testing.T) {
	got, err := parseTools([]string{"node", " Postgres", "node"}, system.DNF, false)
	if err != nil || len(got) != 2 || !got[1].inDocker {
		t.Errorf("got %+v, %v", got, err)
	}
	if _, err := parseTools([]string{"nope"}, system.DNF, false); err == nil {
		t.Error("unknown tool was accepted")
	}
	if _, err := parseTools([]string{"mongodb"}, system.DNF, true); err == nil {
		t.Error("mongodb has no system install")
	}
}

func TestCutOffToolAsksForSudoAgain(t *testing.T) {
	if system.IsRoot() {
		t.Skip("root never needs sudo")
	}
	// sh exists everywhere, so this tool looks installed
	tool := choice{}
	tool.tool.ID, tool.tool.Bins = "docker", []string{"sh"}
	p := plan{pm: system.DNF, choices: []choice{tool}}
	if p.needsSudo() {
		t.Error("an installed tool must not ask for the password")
	}
	p.left = map[string]installer.Entry{"docker": {Status: installer.Running}}
	if !p.needsSudo() {
		t.Error("a cut off install needs the password again")
	}
}

func TestFirstCtrlCStopsSecondLeaves(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	m, cmd := progress{stop: cancel}.Update(key("ctrl+c"))
	if cmd != nil || ctx.Err() == nil {
		t.Fatal("first ctrl+c should cancel the work and stay open")
	}
	if _, cmd = m.Update(key("ctrl+c")); cmd == nil {
		t.Error("second ctrl+c should leave")
	}
}
