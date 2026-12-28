package uninstall

import (
	tea "charm.land/bubbletea/v2"
	"github.com/ribesh07/uma/internal/ui"
)

type picker struct {
	items         []item
	cursor        int
	accepted      bool
	message       string
	width, height int
}

// pick shows the menu and returns the selection, empty when the user quits
func pick(items []item) ([]item, error) {
	final, err := tea.NewProgram(picker{items: items}).Run()
	if err != nil {
		return nil, err
	}
	m := final.(picker)
	if !m.accepted {
		return nil, nil
	}
	return m.selection(), nil
}

func (m picker) selection() []item {
	var out []item
	for _, it := range m.items {
		if it.selected {
			out = append(out, it)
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
		it := &m.items[m.cursor]
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit
		case "up", "k":
			m.cursor = max(0, m.cursor-1)
		case "down", "j":
			m.cursor = min(len(m.items)-1, m.cursor+1)
		case "space":
			if it.service != nil && !it.container {
				m.message = "only the data of " + it.name + " is left, press d to delete it"
				return m, nil
			}
			it.selected = !it.selected
			// no selection, no data loss
			it.deleteData = false
		case "d":
			if !it.hasData {
				m.message = it.name + " has no data that uma could delete"
				return m, nil
			}
			it.deleteData = !it.deleteData
			it.selected = it.deleteData || it.container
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

func (m picker) View() tea.View {
	var body []string
	for i, it := range m.items {
		box := "[ ]"
		if it.selected {
			box = ui.Bad.Render("[x]")
		}
		detail := ui.Dim.Render(it.effect())
		switch {
		case it.deleteData:
			detail = ui.Bad.Render(it.effect())
		case it.service != nil && !it.container:
			detail = ui.Dim.Render("removed earlier, its data is still here")
		}
		body = append(body, ui.Cursor(i == m.cursor)+box+" "+ui.Cell(it.name, 17)+ui.Cell(it.where(), 8)+detail)
	}
	header := []string{ui.Title.Render("uma uninstall") + ui.Dim.Render("  only things uma installed"), ""}
	footer := []string{"", ui.Warn.Render(m.message), ui.Help(
		"space", "select", "d", "also delete data", "enter", "continue", "q", "quit")}
	view := tea.NewView(ui.Page(m.width, m.height, header, body, footer, m.cursor))
	view.AltScreen = true
	return view
}
