package setup

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/ribesh07/uma/internal/catalog"
	"github.com/ribesh07/uma/internal/installer"
	"github.com/ribesh07/uma/internal/system"
	"github.com/ribesh07/uma/internal/ui"
)

// option is one row in the menu
type option struct {
	choice
	selected  bool
	installed bool
	usable    bool // false when this system has no way to install it
}

type picker struct {
	pm            system.PackageManager
	options       []option
	cursor        int
	resumed       int
	message       string
	accepted      bool
	width, height int
}

// pick shows the menu and returns the selection, empty when the user quits
func pick(pm system.PackageManager, left map[string]installer.Entry, onSystem bool) ([]choice, error) {
	final, err := tea.NewProgram(newPicker(pm, left, onSystem)).Run()
	if err != nil {
		return nil, err
	}
	m := final.(picker)
	if !m.accepted {
		return nil, nil
	}
	return m.selection(), nil
}

func newPicker(pm system.PackageManager, left map[string]installer.Entry, onSystem bool) picker {
	m := picker{pm: pm}
	for _, tool := range catalog.All {
		o := option{choice: choice{tool: tool}, installed: tool.Installed()}
		o.inDocker = tool.Service != "" && (!onSystem || !tool.OnSystem(pm))
		o.usable = o.inDocker || tool.OnSystem(pm)
		// continue where the last run stopped
		if entry, ok := left[tool.ID]; ok && o.usable {
			o.selected = true
			o.inDocker = tool.Service != "" && (entry.InDocker || !tool.OnSystem(pm))
			m.resumed++
		}
		m.options = append(m.options, o)
	}
	return m
}

func (m picker) selection() []choice {
	var out []choice
	for _, o := range m.options {
		if o.selected {
			out = append(out, o.choice)
		}
	}
	return out
}

func (m picker) Init() tea.Cmd { return nil }

func (m picker) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyPressMsg:
		m.message = ""
		current := &m.options[m.cursor]
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit
		case "up", "k":
			m.cursor = max(0, m.cursor-1)
		case "down", "j":
			m.cursor = min(len(m.options)-1, m.cursor+1)
		case "space", "x":
			if current.usable {
				current.selected = !current.selected
			} else {
				m.message = current.tool.Name + " cannot be installed on this system"
			}
		case "m":
			m.message = current.switchMode(m.pm)
		case "enter":
			if len(m.selection()) == 0 {
				m.message = "press space to select something first"
				return m, nil
			}
			m.accepted = true
			return m, tea.Quit
		}
	}
	return m, nil
}

// switchMode moves a database between Docker and the system
func (o *option) switchMode(pm system.PackageManager) string {
	switch {
	case o.tool.Service == "":
		return o.tool.Name + " is always installed on the system"
	case !o.tool.OnSystem(pm):
		return o.tool.Name + " can only run in Docker"
	}
	o.inDocker = !o.inDocker
	return ""
}

func (m picker) View() tea.View {
	manager := string(m.pm)
	if manager == "" {
		manager = "no package manager"
	}
	header := []string{ui.Title.Render("uma init") + ui.Dim.Render("  "+manager), ""}
	if m.resumed > 0 {
		header = append(header, ui.Warn.Render(fmt.Sprintf("%d unfinished from last time, already selected", m.resumed)), "")
	}

	var body []string
	cursorLine, group := 0, ""
	for i, o := range m.options {
		if o.tool.Group != group {
			if group != "" {
				body = append(body, "")
			}
			group = o.tool.Group
			body = append(body, ui.Header.Render(group))
		}
		if i == m.cursor {
			cursorLine = len(body)
		}
		body = append(body, m.row(i, o))
	}

	footer := []string{"", ui.Warn.Render(m.message), ui.Help(
		"space", "select", "m", "docker/system", "enter", "install", "q", "quit")}
	view := tea.NewView(ui.Page(m.width, m.height, header, body, footer, cursorLine))
	view.AltScreen = true
	return view
}

func (m picker) row(i int, o option) string {
	box := "[ ]"
	if o.selected {
		box = ui.Good.Render("[x]")
	}
	where := ""
	if o.tool.Service != "" {
		where = "system"
		if o.inDocker {
			where = "docker"
		}
	}
	state := ""
	switch {
	case !o.usable:
		state = ui.Dim.Render("not available here")
	case o.installed && !o.inDocker:
		state = ui.Good.Render("installed")
	}
	return ui.Cursor(i == m.cursor) + box + " " + ui.Cell(o.tool.Name, 14) +
		ui.Cell(where, 8) + ui.Dim.Render(ui.Cell(o.tool.Note, 28)) + state
}
