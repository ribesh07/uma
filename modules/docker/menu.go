package docker

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/ribesh07/uma/internal/docker"
	"github.com/ribesh07/uma/internal/ui"
)

const refreshEvery = 2 * time.Second

// messages that arrive from background commands
type (
	listMsg struct {
		items []docker.Container
		err   error
	}
	refreshMsg struct{}
	actionMsg  struct {
		id, text string
		err      error
	}
	shellMsg struct{ err error }
	imageMsg struct{ err error }
)

type menu struct {
	client        *docker.Client
	project       string // only this compose project, empty for all
	items         []docker.Container
	loaded        bool
	selected      string            // container id, stays the same when the list moves
	busy          map[string]string // container id -> what is happening
	filter        textinput.Model
	logs          *ui.LogView
	message       string
	width, height int
}

func newMenu(client *docker.Client, project string) menu {
	filter := textinput.New()
	filter.Prompt = "/"
	filter.Placeholder = "container name"
	return menu{client: client, project: project, busy: map[string]string{}, filter: filter}
}

func (m menu) Init() tea.Cmd {
	return m.load
}

// load reads the container list
func (m menu) load() tea.Msg {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	items, err := m.client.List(ctx, m.project)
	return listMsg{items: items, err: err}
}

// visible returns the containers that match the filter
func (m menu) visible() []docker.Container {
	want := strings.ToLower(strings.TrimSpace(m.filter.Value()))
	var out []docker.Container
	for _, c := range m.items {
		if strings.Contains(strings.ToLower(c.Name), want) {
			out = append(out, c)
		}
	}
	return out
}

// position is the row of the selected container, or the first row
func (m menu) position() int {
	for i, c := range m.visible() {
		if c.ID == m.selected {
			return i
		}
	}
	return 0
}

func (m menu) current() (docker.Container, bool) {
	list := m.visible()
	if len(list) == 0 {
		return docker.Container{}, false
	}
	return list[m.position()], true
}

func (m *menu) move(step int) {
	if list := m.visible(); len(list) > 0 {
		m.selected = list[min(max(0, m.position()+step), len(list)-1)].ID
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
		if msg.err != nil {
			m.message = ui.OneLine(msg.err.Error())
		} else {
			m.items = msg.items
			// pin the row, so a new container does not move the selection
			if c, ok := m.current(); ok {
				m.selected = c.ID
			}
		}
		// the next refresh starts only after this one ended
		return m, tea.Tick(refreshEvery, func(time.Time) tea.Msg { return refreshMsg{} })

	case refreshMsg:
		return m, m.load

	case actionMsg:
		delete(m.busy, msg.id)
		m.message = msg.text
		if msg.err != nil {
			m.message = ui.OneLine(msg.err.Error())
		}
		return m, m.reloadOnce

	case reloadedMsg:
		if msg.err == nil {
			m.items = msg.items
		}
		return m, nil

	case shellMsg:
		// the exit code of the last command in the shell is not an error
		if _, exited := msg.err.(*exec.ExitError); msg.err != nil && !exited {
			m.message = ui.OneLine(msg.err.Error())
		}
		return m, nil

	case imageMsg:
		if msg.err != nil {
			m.message = ui.OneLine(msg.err.Error())
		}
		return m, nil

	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			m.closeLogs()
			return m, tea.Quit
		}
		switch {
		case m.logs != nil:
			if key := msg.String(); key == "esc" || key == "q" {
				m.closeLogs()
				return m, nil
			}
			return m, m.logs.Update(msg)
		case m.filter.Focused():
			return m.filterKey(msg)
		default:
			return m.menuKey(msg)
		}
	}

	// everything else belongs to the log view or the filter
	if m.logs != nil {
		return m, m.logs.Update(msg)
	}
	var cmd tea.Cmd
	m.filter, cmd = m.filter.Update(msg)
	return m, cmd
}

// reloadedMsg is an extra refresh after an action, outside the timer
type reloadedMsg listMsg

func (m menu) reloadOnce() tea.Msg {
	return reloadedMsg(m.load().(listMsg))
}

func (m *menu) closeLogs() {
	if m.logs != nil {
		m.logs.Close()
		m.logs = nil
	}
}

// filterKey handles typing a container name
func (m menu) filterKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		m.filter.Blur()
		return m, nil
	case "esc":
		m.filter.Reset()
		m.filter.Blur()
		return m, nil
	case "up":
		m.move(-1)
		return m, nil
	case "down":
		m.move(1)
		return m, nil
	}
	var cmd tea.Cmd
	m.filter, cmd = m.filter.Update(msg)
	return m, cmd
}

func (m menu) menuKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	m.message = ""
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "esc":
		m.filter.Reset()
		return m, nil
	case "up", "k":
		m.move(-1)
		return m, nil
	case "down", "j":
		m.move(1)
		return m, nil
	case "/":
		return m, m.filter.Focus()
	case "b":
		return m, m.image(func() error { return build(context.Background(), m.client, "", "") })
	case "p":
		return m, m.image(func() error { return push(context.Background(), m.client, "") })
	}

	// the keys below need a container
	c, ok := m.current()
	if !ok {
		return m, nil
	}
	switch msg.String() {
	case "space", "s":
		if c.Running() {
			return m, m.act(c, "stopping", "stopped", m.client.Stop)
		}
		return m, m.act(c, "starting", "started", m.client.Start)
	case "r":
		return m, m.act(c, "restarting", "restarted", m.client.Restart)
	case "l":
		var cmd tea.Cmd
		m.logs, cmd = ui.OpenLogs(c.Name, func(ctx context.Context) *exec.Cmd {
			return m.client.Logs(ctx, c.ID, true)
		}, m.width, m.height)
		return m, cmd
	case "enter", "e":
		if !c.Running() {
			m.message = c.Name + " is stopped, press space to start it"
			return m, nil
		}
		shell := m.client.Shell(context.Background(), c.ID)
		return m, tea.ExecProcess(shell, func(err error) tea.Msg { return shellMsg{err} })
	}
	return m, nil
}

// image leaves the menu for a build or push in the folder where uma was started
func (m menu) image(do func() error) tea.Cmd {
	return tea.Exec(job{do}, func(err error) tea.Msg { return imageMsg{err} })
}

// act runs start, stop or restart in the background
func (m menu) act(c docker.Container, doing, done string, do func(context.Context, string) error) tea.Cmd {
	if m.busy[c.ID] != "" {
		return nil
	}
	m.busy[c.ID] = doing
	return func() tea.Msg {
		err := do(context.Background(), c.ID)
		return actionMsg{id: c.ID, text: c.Name + " " + done, err: err}
	}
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
	list := m.visible()
	running := 0
	for _, c := range m.items {
		if c.Running() {
			running++
		}
	}
	title := "uma docker"
	if m.project != "" {
		title += " " + m.project
	}
	header := []string{ui.Title.Render(title) +
		ui.Dim.Render(fmt.Sprintf("  %d running, %d total", running, len(m.items)))}
	if m.filter.Focused() || m.filter.Value() != "" {
		header = append(header, m.filter.View())
	} else {
		header = append(header, "")
	}

	// names get the space they need, up to a limit
	nameWidth := 12
	for _, c := range list {
		nameWidth = min(36, max(nameWidth, len(c.Name)+2))
	}
	header = append(header, ui.Dim.Render("    "+ui.Cell("NAME", nameWidth)+ui.Cell("STATUS", 26)+ui.Cell("IMAGE", 30)+"PORTS"))

	var body []string
	at := m.position()
	for i, c := range list {
		status := c.Status
		if doing := m.busy[c.ID]; doing != "" {
			status = doing + "…"
		}
		body = append(body, ui.Cursor(i == at)+ui.Dot(c.Running())+" "+ui.Cell(c.Name, nameWidth)+
			ui.Cell(status, 26)+ui.Dim.Render(ui.Cell(c.Image, 29))+" "+c.Ports)
	}
	if len(list) == 0 {
		text := "no containers yet, try: uma services"
		switch {
		case !m.loaded:
			text = "loading…"
		case len(m.items) > 0:
			text = "no container matches"
		}
		body = append(body, "  "+ui.Dim.Render(text))
	}

	help := ui.Help("space", "start/stop", "r", "restart", "l", "logs", "enter", "shell", "/", "find", "q", "quit")
	if m.filter.Focused() {
		help = ui.Help("type", "a name", "enter", "use filter", "esc", "clear")
	}
	return ui.Page(m.width, m.height, header, body, []string{"", ui.Warn.Render(m.message), help,
		ui.Help("b", "build this folder", "p", "push its image")}, at)
}
