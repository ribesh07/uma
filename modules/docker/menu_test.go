package docker

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/ribesh07/uma/internal/docker"
)

func loaded(items ...docker.Container) menu {
	m, _ := newMenu(&docker.Client{}, "").Update(listMsg{items: items})
	return m.(menu)
}

func press(m menu, text string) (menu, tea.Cmd) {
	next, cmd := m.Update(tea.KeyPressMsg{Code: rune(text[0]), Text: text})
	return next.(menu), cmd
}

var (
	web = docker.Container{ID: "1", Name: "web", State: "running"}
	db  = docker.Container{ID: "2", Name: "db", State: "exited"}
)

func TestSelectionFollowsContainerWhenListMoves(t *testing.T) {
	m, _ := press(loaded(web, db), "j")
	next, _ := m.Update(listMsg{items: []docker.Container{db, web}})
	if c, _ := next.(menu).current(); c.ID != db.ID {
		t.Errorf("selected %s, want db", c.Name)
	}
}

func TestFindByName(t *testing.T) {
	m, _ := press(loaded(web, db), "/")
	m, _ = press(m, "d")
	if got := m.visible(); len(got) != 1 || got[0].ID != db.ID {
		t.Errorf("visible = %v, want only db", got)
	}
}

func TestShellNeedsRunningContainer(t *testing.T) {
	m, _ := press(loaded(db), "e")
	if !strings.Contains(m.message, "stopped") {
		t.Errorf("message = %q", m.message)
	}
}

func TestActionRunsOncePerContainer(t *testing.T) {
	m, first := press(loaded(web), "s")
	_, second := press(m, "s")
	if first == nil || second != nil {
		t.Error("a busy container must ignore a second action")
	}
}

func TestEmptyListIgnoresKeys(t *testing.T) {
	m := loaded()
	for _, k := range []string{"j", "k", "s", "r", "l", "e"} {
		m, _ = press(m, k)
	}
}
