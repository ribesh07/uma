package services

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/ribesh07/uma/external"
	"github.com/ribesh07/uma/internal/system"
	"github.com/ribesh07/uma/internal/ui"
)

const refreshEvery = 2 * time.Second

// messages that arrive from background commands
type (
	statusMsg struct {
		items []external.Status
		err   error
		timed bool // part of the refresh timer
	}
	refreshMsg struct{}
	actionMsg  struct {
		id, text string
		err      error
	}
)

type panel struct {
	title         string
	manager       *external.Manager
	services      []external.Service
	status        map[string]external.Status
	busy          map[string]string // service id -> what is happening
	cursor        int
	autoStart     bool
	detail        *detail // the opened service, nil shows the list
	leaving       bool
	logDir        string
	logs          *ui.LogView
	message       string
	width, height int
}

func showPanel(title string, manager *external.Manager, list []external.Service, autoStart bool) error {
	dir, err := system.StateDir()
	if err != nil {
		return err
	}
	_, err = tea.NewProgram(newPanel(title, manager, list, autoStart, filepath.Join(dir, "logs"))).Run()
	return err
}

func newPanel(title string, manager *external.Manager, list []external.Service, autoStart bool, logDir string) panel {
	return panel{
		title: title, manager: manager, services: list, autoStart: autoStart, logDir: logDir,
		status: map[string]external.Status{}, busy: map[string]string{},
	}
}

func (m panel) Init() tea.Cmd {
	cmds := []tea.Cmd{m.load(true)}
	if m.autoStart {
		for _, s := range m.services {
			cmds = append(cmds, m.start(s))
		}
	}
	return tea.Batch(cmds...)
}

// load reads the state of every service
func (m panel) load(timed bool) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		msg := statusMsg{timed: timed}
		for _, s := range m.services {
			status, err := m.manager.Status(ctx, s)
			if err != nil {
				msg.err = err
			}
			msg.items = append(msg.items, status)
		}
		return msg
	}
}

func (m panel) pullLog(s external.Service) string {
	return filepath.Join(m.logDir, "service-"+s.ID+".log")
}

// start runs in the background and reports back
func (m panel) start(s external.Service) tea.Cmd {
	if m.busy[s.ID] != "" {
		return nil
	}
	m.busy[s.ID] = "starting"
	return func() tea.Msg {
		ctx := context.Background()
		log, err := system.OpenLog(m.pullLog(s))
		if err != nil {
			return actionMsg{id: s.ID, err: err}
		}
		defer log.Close()
		if err := m.manager.Start(ctx, s, log); err != nil {
			return actionMsg{id: s.ID, err: err}
		}
		status, err := m.manager.Status(ctx, s)
		if err == nil && s.Web && status.Running {
			err = m.manager.WaitWeb(ctx, status.Address())
		}
		return actionMsg{id: s.ID, text: s.Name + " is ready", err: err}
	}
}

func (m panel) stop(s external.Service) tea.Cmd {
	if m.busy[s.ID] != "" {
		return nil
	}
	m.busy[s.ID] = "stopping"
	return func() tea.Msg {
		err := m.manager.Stop(context.Background(), s)
		return actionMsg{id: s.ID, text: s.Name + " stopped, its data is kept", err: err}
	}
}

func (m panel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		if m.logs != nil {
			m.logs.Resize(msg.Width, msg.Height)
		}
		return m, nil

	case statusMsg:
		for _, s := range msg.items {
			m.status[s.Service.ID] = s
		}
		if msg.err != nil {
			m.message = ui.OneLine(msg.err.Error())
		}
		if msg.timed {
			return m, tea.Tick(refreshEvery, func(time.Time) tea.Msg { return refreshMsg{} })
		}
		return m, nil

	case refreshMsg:
		return m, m.load(true)

	case actionMsg:
		delete(m.busy, msg.id)
		m.message = msg.text
		if msg.err != nil {
			m.message = ui.OneLine(msg.err.Error())
		}
		// the user already asked to leave
		if m.leaving && len(m.busy) == 0 {
			return m, tea.Quit
		}
		if m.detail != nil {
			return m, tea.Batch(m.load(false), m.loadVolume(m.detail.id))
		}
		return m, m.load(false)

	case volumeMsg:
		if m.detail != nil && m.detail.id == msg.id {
			m.detail.volume = msg
		}
		return m, nil

	case tea.KeyPressMsg:
		if m.logs != nil {
			switch msg.String() {
			case "esc", "q":
				m.closeLogs()
				return m, nil
			case "ctrl+c":
				m.closeLogs()
				return m, tea.Quit
			}
			return m, m.logs.Update(msg)
		}
		if m.detail != nil {
			return m.detailKey(msg)
		}
		return m.key(msg)
	}
	if m.logs != nil {
		return m, m.logs.Update(msg)
	}
	return m, nil
}

func (m *panel) closeLogs() {
	m.logs.Close()
	m.logs = nil
}

// remove deletes the container, and its volume only when asked
func (m panel) remove(s external.Service, data bool) tea.Cmd {
	if m.busy[s.ID] != "" {
		return nil
	}
	m.busy[s.ID] = "removing"
	text := s.Name + " removed"
	switch {
	case data:
		text = s.Name + " and its data are deleted"
	case s.Volume != "":
		text += ", its data is kept"
	}
	return func() tea.Msg {
		err := m.manager.Remove(context.Background(), s, data)
		return actionMsg{id: s.ID, text: text, err: err}
	}
}

func (m panel) key(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	m.message = ""
	service := m.services[m.cursor]
	status := m.status[service.ID]

	switch msg.String() {
	case "q", "esc", "ctrl+c":
		return m.quit()
	case "up", "k":
		m.cursor = max(0, m.cursor-1)
	case "down", "j":
		m.cursor = min(len(m.services)-1, m.cursor+1)
	case "enter":
		m.detail = &detail{id: service.ID}
		return m, m.loadVolume(service.ID)
	case "space", "s":
		return m, m.toggle(service, status)
	case "o":
		m.open(service, status)
	case "l":
		return m.showLogs(service, status)
	}
	return m, nil
}

// quit lets a start or stop finish first, a second press leaves now
func (m panel) quit() (tea.Model, tea.Cmd) {
	if len(m.busy) > 0 && !m.leaving {
		m.leaving = true
		return m, nil
	}
	return m, tea.Quit
}

func (m panel) toggle(s external.Service, status external.Status) tea.Cmd {
	if status.Running {
		return m.stop(s)
	}
	return m.start(s)
}

// open shows the web page of a service
func (m *panel) open(s external.Service, status external.Status) {
	switch {
	case !status.Running:
		m.message = s.Name + " is stopped, start it first"
	case !s.Web:
		m.message = s.Name + " has no web page, use DBX to browse it"
	default:
		if err := system.OpenURL(status.Address()); err != nil {
			m.message = err.Error()
		}
	}
}

func (m panel) showLogs(s external.Service, status external.Status) (tea.Model, tea.Cmd) {
	if !status.Exists {
		m.message = s.Name + " has no logs yet"
		return m, nil
	}
	var cmd tea.Cmd
	m.logs, cmd = ui.OpenLogs(s.Name, func(ctx context.Context) *exec.Cmd {
		return m.manager.Docker.Logs(ctx, s.ContainerName(), true)
	}, m.width, m.height)
	return m, cmd
}

func (m panel) View() tea.View {
	content := ""
	switch {
	case m.logs != nil:
		content = m.logs.View()
	case m.detail != nil:
		content = m.detailView()
	default:
		content = m.list()
	}
	view := tea.NewView(content)
	view.AltScreen = true
	return view
}

func (m panel) list() string {
	header := []string{ui.Title.Render(m.title) + ui.Dim.Render("  local only, data is kept when stopped"), ""}

	var body []string
	cursorLine, group := 0, ""
	for i, s := range m.services {
		if s.Group != group {
			if group != "" {
				body = append(body, "")
			}
			group = s.Group
			body = append(body, ui.Header.Render(group))
		}
		if i == m.cursor {
			cursorLine = len(body)
		}
		status := m.status[s.ID]
		body = append(body, ui.Cursor(i == m.cursor)+ui.Dot(status.Running)+" "+ui.Cell(s.Name, 14)+m.summary(s, status))
	}

	footer := []string{"", m.hint(), ui.Warn.Render(m.message),
		ui.Help("enter", "details and delete", "space", "start/stop", "o", "open", "l", "logs", "q", "quit")}
	if m.leaving {
		footer[2] = ui.Warn.Render("Finishing first, press q again to leave now.")
	}
	return ui.Page(m.width, m.height, header, body, footer, cursorLine)
}

// summary is the text after the service name
func (m panel) summary(s external.Service, status external.Status) string {
	if doing := m.busy[s.ID]; doing != "" {
		line := ""
		if doing == "starting" {
			line = ui.OneLine(system.LastLine(m.pullLog(s)))
		}
		return ui.Warn.Render(doing+"… ") + ui.Dim.Render(line)
	}
	if status.Running {
		return ui.Link.Render(status.Address())
	}
	return ui.Dim.Render(s.Note)
}

// hint explains how DBX and Adminer reach a uma database
func (m panel) hint() string {
	s := m.services[m.cursor]
	if s.Group == external.Databases {
		return ui.Dim.Render(fmt.Sprintf("from DBX or Adminer use host %s, port %d", s.ContainerName(), s.Ports[0].Container))
	}
	if s.ID == "dbx" || s.ID == "adminer" {
		return ui.Dim.Render("databases started by uma are reachable as uma-postgres, uma-mariadb, uma-mssql, uma-redis, …")
	}
	return ""
}
