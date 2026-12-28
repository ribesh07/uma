package services

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/ribesh07/uma/external"
	"github.com/ribesh07/uma/internal/ui"
)

// detail is the screen of one service, with everything you can do to it
type detail struct {
	id      string
	row     int
	volume  volumeMsg
	confirm string // action that waits for y
}

// volumeMsg says if the service has data, and how much
type volumeMsg struct {
	id     string
	loaded bool
	exists bool
	size   string
}

// choice is one row of the action list
type choice struct {
	id   string
	text string
	note string
}

const (
	actToggle       = "toggle"
	actOpen         = "open"
	actLogs         = "logs"
	actDelete       = "delete"
	actDeleteVolume = "delete volume"
)

// loadVolume looks for the volume in the background
func (m panel) loadVolume(id string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		service, _ := external.Find(id)
		msg := volumeMsg{id: id, loaded: true}
		exists, err := m.manager.HasData(ctx, service)
		if err != nil || !exists {
			return msg
		}
		msg.exists = true
		// the size is nice to have, deleting works without it
		msg.size, _ = m.manager.VolumeSize(ctx, service)
		return msg
	}
}

// choices are the actions that make sense right now
func (m panel) choices(s external.Service, status external.Status) []choice {
	list := []choice{{actToggle, "Start", ""}}
	if status.Running {
		list[0].text = "Stop"
		if s.Web {
			list = append(list, choice{actOpen, "Open in browser", ""})
		}
	}
	if status.Exists {
		list = append(list, choice{actLogs, "Logs", ""})
		note := ""
		if m.detail.volume.exists {
			note = "keeps the volume"
		}
		list = append(list, choice{actDelete, "Delete service", note})
	}
	if m.detail.volume.exists {
		// docker cannot delete a volume while its container exists
		text := "Delete volume"
		if status.Exists {
			text = "Delete service and volume"
		}
		list = append(list, choice{actDeleteVolume, text, "all data is lost"})
	}
	return list
}

func (m panel) detailKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	m.message = ""
	d := *m.detail // work on a copy, like the rest of the model
	m.detail = &d
	service, _ := external.Find(d.id)
	status := m.status[d.id]
	list := m.choices(service, status)
	// the list can get shorter after an action
	d.row = min(d.row, len(list)-1)

	// the question takes the next key, anything but y cancels
	if d.confirm != "" {
		action := d.confirm
		d.confirm = ""
		if msg.String() != "y" {
			m.message = "nothing was deleted"
			return m, nil
		}
		d.row = 0
		return m, m.remove(service, action == actDeleteVolume)
	}

	switch msg.String() {
	case "ctrl+c":
		return m.quit()
	case "q", "esc":
		m.detail = nil
	case "up", "k":
		d.row = max(0, d.row-1)
	case "down", "j":
		d.row = min(len(list)-1, d.row+1)
	case "enter", "space":
		if m.busy[d.id] != "" {
			m.message = service.Name + " is still " + m.busy[d.id]
			return m, nil
		}
		switch action := list[d.row].id; action {
		case actToggle:
			return m, m.toggle(service, status)
		case actOpen:
			m.open(service, status)
		case actLogs:
			return m.showLogs(service, status)
		default:
			d.confirm = action
		}
	}
	return m, nil
}

func (m panel) detailView() string {
	d := m.detail
	service, _ := external.Find(d.id)
	status := m.status[d.id]

	state := "not created"
	switch {
	case status.Running:
		state = ui.Good.Render("running")
	case status.Exists:
		state = "stopped"
	}
	volume := "none"
	switch {
	case service.Volume == "":
		volume = "none, this service keeps no data"
	case !d.volume.loaded:
		volume = "loading…"
	case d.volume.exists:
		volume = service.VolumeName() + "  " + d.volume.size
	}
	field := func(name, value string) string { return "  " + ui.Dim.Render(ui.Cell(name, 11)) + value }

	body := []string{field("Status", state)}
	if status.Running {
		body = append(body, field("Address", ui.Link.Render(status.Address())))
	}
	body = append(body,
		field("Image", service.Image),
		field("Container", service.ContainerName()),
		field("Volume", volume), "")

	cursor := 0
	list := m.choices(service, status)
	for i, c := range list {
		active := i == min(d.row, len(list)-1)
		if active {
			cursor = len(body)
		}
		text := ui.Cell(c.text, 28)
		if c.id == actDelete || c.id == actDeleteVolume {
			text = ui.Bad.Render(text)
		}
		body = append(body, ui.Cursor(active)+text+ui.Dim.Render(c.note))
	}

	line := ui.Warn.Render(m.message)
	switch {
	case d.confirm == actDelete:
		line = ui.Bad.Render("Delete " + service.Name + "? Press y to delete, any other key cancels.")
	case d.confirm == actDeleteVolume:
		line = ui.Bad.Render("Delete ALL DATA of " + service.Name + " forever? Press y to delete, any other key cancels.")
	case m.leaving:
		line = ui.Warn.Render("Finishing first, press ctrl+c again to leave now.")
	case m.busy[d.id] != "":
		line = m.summary(service, status)
	}
	header := []string{ui.Title.Render(m.title) + " " + ui.Header.Render(service.Name), ""}
	footer := []string{"", line, ui.Help("↑/↓", "move", "enter", "do it", "esc", "back")}
	return ui.Page(m.width, m.height, header, body, footer, cursor)
}
