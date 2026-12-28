package uninstall

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/ribesh07/uma/external"
)

var (
	pgDocker = item{id: "postgres", name: "PostgreSQL", service: &external.Service{ID: "postgres"}, container: true, hasData: true}
	pgSystem = item{id: "postgres", name: "PostgreSQL", packages: []string{"postgresql-server"}}
	onlyData = item{id: "redis", name: "Redis", service: &external.Service{ID: "redis"}, hasData: true}
)

func press(m picker, keys ...string) picker {
	for _, k := range keys {
		msg := tea.KeyPressMsg{Code: rune(k[0]), Text: k}
		if k == "space" {
			msg = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
		}
		next, _ := m.Update(msg)
		m = next.(picker)
	}
	return m
}

func TestChooseKeepsDataByDefault(t *testing.T) {
	items := []item{pgSystem, pgDocker, onlyData}
	got, err := choose(items, []string{"postgres"}, false, false)
	if err != nil || got[0].service == nil || got[0].deleteData {
		t.Errorf("got %+v, %v, want the Docker one with its data kept", got, err)
	}
	if got, err := choose(items, []string{"postgres"}, true, false); err != nil || got[0].service != nil {
		t.Errorf("--system gave %+v, %v", got, err)
	}
	if _, err := choose(items, []string{"redis"}, false, false); err == nil || !strings.Contains(err.Error(), "--data") {
		t.Errorf("only data left: %v", err)
	}
}

func TestChooseRefusesWhatUmaDidNotInstall(t *testing.T) {
	if _, err := choose([]item{pgDocker}, []string{"git"}, false, false); err == nil {
		t.Error("git was accepted")
	}
	if got, err := choose([]item{pgDocker}, []string{"postgres"}, true, false); err == nil {
		t.Errorf("--system fell back to %+v", got)
	}
}

func TestPickerNeedsItsOwnKeyForData(t *testing.T) {
	m := press(picker{items: []item{pgDocker}}, "space")
	if got := m.selection(); len(got) != 1 || got[0].deleteData {
		t.Errorf("space selected %+v", got)
	}
	m = press(m, "d")
	if got := m.selection(); len(got) != 1 || !got[0].deleteData {
		t.Errorf("d selected %+v", got)
	}
	m = press(m, "space")
	if got := m.selection(); len(got) != 0 {
		t.Errorf("still selected: %+v", got)
	}
	if m = press(m, "space"); m.selection()[0].deleteData {
		t.Error("selecting again brought back the data deletion")
	}
}

func TestPickerDataOnlyRow(t *testing.T) {
	m := press(picker{items: []item{onlyData}}, "space")
	if len(m.selection()) != 0 {
		t.Error("space selected a row with nothing but data")
	}
	if m = press(m, "d"); len(m.selection()) != 1 {
		t.Error("d did not select the data")
	}
	if m = press(m, "d"); len(m.selection()) != 0 {
		t.Error("second d did not unselect")
	}
}

func TestShortPreview(t *testing.T) {
	apt := "Reading package lists...\nRemv npm [9.2.0] [terser:amd64 ]\nRemv nodejs [20.19]\n"
	if got := shortPreview(apt); got != "remove 2 packages: npm nodejs" {
		t.Errorf("apt: got %q", got)
	}
	if got := shortPreview(" Removing:\n  nodejs\n"); got != "Removing:\n  nodejs" {
		t.Errorf("others: got %q", got)
	}
}
