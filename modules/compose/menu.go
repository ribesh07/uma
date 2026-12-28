package compose

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/ribesh07/uma/internal/docker"
	"github.com/ribesh07/uma/internal/system"
	"github.com/ribesh07/uma/internal/ui"
)

const refreshEvery = 2 * time.Second

// messages that arrive from background commands
type (
	listMsg struct {
		items []docker.Project
		err   error
		timed bool // part of the refresh timer
	}
	refreshMsg struct{}
	actionMsg  struct {
		name, text string
		err        error
	}
	writtenMsg struct {
		result *writer
		err    error
	}
)

type menu struct {
	client        *docker.Client
	workDir       string // where uma was started
	stateDir      string
	savedDir      string // projects made in uma
	items         []docker.Project
	loaded        bool
	selected      string            // project name, stays the same when the list moves
	busy          map[string]string // project name -> what is happening
	removing      string            // project that waits for y or n
	open          string            // project to show the containers of
	leaving       bool
	logs          *ui.LogView
	message       string
	width, height int
}

// pickProject shows the menu. It returns a project to open, or "" to quit.
func pickProject(client *docker.Client, selected string) (string, error) {
	workDir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	stateDir, err := system.StateDir()
	if err != nil {
		return "", err
	}
	savedDir, err := system.ComposeDir()
	if err != nil {
		return "", err
	}
	final, err := tea.NewProgram(menu{
		client: client, workDir: workDir, stateDir: stateDir, savedDir: savedDir, selected: selected, busy: map[string]string{},
	}).Run()
	if err != nil {
		return "", err
	}
	return final.(menu).open, nil
}

func (m menu) Init() tea.Cmd {
	return m.load(true)
}

func (m menu) load(timed bool) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		items, err := m.client.Projects(ctx, m.workDir, m.savedDir)
		return listMsg{items: items, err: err, timed: timed}
	}
}

func (m menu) position() int {
	for i, p := range m.items {
		if p.Name == m.selected {
			return i
		}
	}
	return 0
}

func (m *menu) move(step int) {
	if len(m.items) > 0 {
		m.selected = m.items[min(max(0, m.position()+step), len(m.items)-1)].Name
	}
}

func (m menu) logFile(name string) string {
	return system.LogFile(m.stateDir, "compose-"+name)
}

// run does a compose command in the background, its output goes to a log file
func (m menu) run(p docker.Project, doing, done string, args []string) tea.Cmd {
	if m.busy[p.Name] != "" {
		return nil
	}
	m.busy[p.Name] = doing
	return func() tea.Msg {
		log, err := system.OpenLog(m.logFile(p.Name))
		if err != nil {
			return actionMsg{name: p.Name, err: err}
		}
		defer log.Close()
		if err := m.client.Stream(context.Background(), log, args...); err != nil {
			// the last line says more than "exit status 1"
			err = fmt.Errorf("%s: %s", p.Name, system.LastLine(m.logFile(p.Name)))
			return actionMsg{name: p.Name, err: err}
		}
		return actionMsg{name: p.Name, text: p.Name + " " + done}
	}
}

func (m menu) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		if m.logs != nil {
			m.logs.Resize(msg.Width, msg.Height)
		}
		return m, nil

	case listMsg:
		m.loaded = true
		if msg.items != nil || msg.err == nil {
			m.items = msg.items
		}
		if msg.err != nil {
			m.message = ui.OneLine(msg.err.Error())
		}
		// pin the row, so a new project does not move the selection
		if len(m.items) > 0 {
			m.selected = m.items[m.position()].Name
		}
		if msg.timed {
			return m, tea.Tick(refreshEvery, func(time.Time) tea.Msg { return refreshMsg{} })
		}
		return m, nil

	case refreshMsg:
		return m, m.load(true)

	case actionMsg:
		delete(m.busy, msg.name)
		m.message = msg.text
		if msg.err != nil {
			m.message = ui.OneLine(msg.err.Error())
		}
		if m.leaving && len(m.busy) == 0 {
			return m, tea.Quit
		}
		return m, m.load(false)

	case writtenMsg:
		m.message = msg.result.message
		if msg.err != nil {
			m.message = ui.OneLine(msg.err.Error())
		}
		if msg.result.name == "" {
			return m, m.load(false)
		}
		p := docker.SavedProject(m.savedDir, msg.result.name)
		// show the new row now, so the next refresh keeps it selected
		if !slices.ContainsFunc(m.items, func(item docker.Project) bool { return item.Name == p.Name }) {
			m.items = append(slices.Clone(m.items), p)
		}
		m.selected = p.Name
		if msg.err == nil && msg.result.start {
			m.message = ""
			return m.up(p)
		}
		return m, m.load(false)

	case tea.KeyPressMsg:
		if m.logs != nil {
			switch msg.String() {
			case "esc", "q", "ctrl+c":
				m.logs.Close()
				m.logs = nil
				if msg.String() == "ctrl+c" {
					return m, tea.Quit
				}
				return m, nil
			}
			return m, m.logs.Update(msg)
		}
		return m.key(msg)
	}
	if m.logs != nil {
		return m, m.logs.Update(msg)
	}
	return m, nil
}

func (m menu) key(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	m.message = ""
	key := msg.String()

	// the question about removing takes the next key
	if m.removing != "" {
		name := m.removing
		m.removing = ""
		for _, p := range m.items {
			if p.Name != name || key != "y" {
				continue
			}
			if p.New {
				m.message = p.Name + " is deleted"
				if err := p.DeleteSaved(); err != nil {
					m.message = err.Error()
				}
				return m, m.load(false)
			}
			return m, m.run(p, "removing", "removed, its volumes are kept", p.Args("down"))
		}
		m.message = "nothing was removed"
		return m, nil
	}

	switch key {
	case "q", "esc", "ctrl+c":
		// let a running command finish first, a second press leaves now
		if len(m.busy) > 0 && !m.leaving {
			m.leaving = true
			return m, nil
		}
		return m, tea.Quit
	case "up", "k":
		m.move(-1)
		return m, nil
	case "down", "j":
		m.move(1)
		return m, nil
	case "n":
		return m, m.write("")
	}

	// the keys below need a project
	if len(m.items) == 0 {
		return m, nil
	}
	p := m.items[m.position()]
	if key == "e" {
		if !p.Saved {
			m.message = "e edits projects made here, this one is in " + p.Dir()
			return m, nil
		}
		return m, m.write(p.Name)
	}
	if p.New && p.Saved && key == "x" {
		m.removing = p.Name
		return m, nil
	}
	if p.New && key != "space" && key != "s" && key != "u" {
		m.message = p.Name + " has no containers yet, press space to create them"
		return m, nil
	}
	switch key {
	case "space", "s":
		switch {
		case p.New:
			return m.up(p)
		case p.Running():
			return m, m.run(p, "stopping", "stopped", p.Args("stop"))
		default:
			return m, m.run(p, "starting", "started", p.Args("start"))
		}
	case "u":
		return m.up(p)
	case "r":
		return m, m.run(p, "restarting", "restarted", p.Args("restart"))
	case "x":
		m.removing = p.Name
	case "l":
		var cmd tea.Cmd
		m.logs, cmd = ui.OpenLogs(p.Name, func(ctx context.Context) *exec.Cmd {
			return m.client.ComposeLogs(ctx, p, true)
		}, m.width, m.height)
		return m, cmd
	case "enter":
		m.open = p.Name
		return m, tea.Quit
	}
	return m, nil
}

// up creates the containers, or applies a changed compose file
func (m menu) up(p docker.Project) (tea.Model, tea.Cmd) {
	args, err := p.UpArgs()
	if err != nil {
		m.message = err.Error()
		return m, nil
	}
	start := m.run(p, "updating", "is up to date", args)
	if start == nil || !p.Saved {
		return m, start
	}
	// the file may have changed since the last check
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := m.client.CheckFile(ctx, p).Problem(); err != nil {
			return actionMsg{name: p.Name, err: fmt.Errorf("%s: %w, press e to fix it", p.Name, err)}
		}
		return start()
	}
}

// write leaves the menu for the editor and comes back after it
func (m menu) write(name string) tea.Cmd {
	w := &writer{client: m.client, savedDir: m.savedDir, name: name}
	return tea.Exec(w, func(err error) tea.Msg { return writtenMsg{result: w, err: err} })
}

func (m menu) View() tea.View {
	content := ""
	if m.logs != nil {
		content = m.logs.View()
	} else {
		content = m.list()
	}
	view := tea.NewView(content)
	view.AltScreen = true
	return view
}

func (m menu) list() string {
	header := []string{
		ui.Title.Render("uma compose") + ui.Dim.Render(fmt.Sprintf("  %d projects", len(m.items))), "",
		ui.Dim.Render("    " + ui.Cell("PROJECT", 24) + ui.Cell("STATUS", 22) + "FOLDER"),
	}

	var body []string
	at := m.position()
	for i, p := range m.items {
		detail := ui.Cell(p.Status, 22) + ui.Dim.Render(p.Dir())
		if doing := m.busy[p.Name]; doing != "" {
			detail = ui.Warn.Render(doing+"… ") + ui.Dim.Render(ui.OneLine(system.LastLine(m.logFile(p.Name))))
		}
		body = append(body, ui.Cursor(i == at)+ui.Dot(p.Running())+" "+ui.Cell(p.Name, 24)+detail)
	}
	if len(m.items) == 0 {
		text := "loading…"
		if m.loaded {
			text = "no projects yet, press n to paste a compose file"
		}
		body = append(body, "  "+ui.Dim.Render(text))
	}

	footer := []string{"", ui.Warn.Render(m.message),
		ui.Help("space", "start/stop", "u", "update", "r", "restart", "l", "logs", "enter", "containers"),
		ui.Help("n", "new", "e", "edit", "x", "remove", "q", "quit")}
	switch {
	case m.removing != "":
		question := "Remove the containers of " + m.removing + "? Volumes are kept. y/n"
		if m.items[at].New {
			question = "Delete the compose file and .env of " + m.removing + "? This cannot be undone. y/n"
		}
		footer[1] = ui.Bad.Render(question)
	case m.leaving:
		footer[1] = ui.Warn.Render("Finishing first, press q again to leave now.")
	}
	return ui.Page(m.width, m.height, header, body, footer, at)
}
