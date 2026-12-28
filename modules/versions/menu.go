package versions

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/ribesh07/uma/internal/system"
	"github.com/ribesh07/uma/internal/ui"
	"github.com/ribesh07/uma/internal/versions"
)

// messages that arrive from background commands
type (
	installedMsg struct {
		all map[string][]versions.Version
		err error
	}
	availableMsg struct {
		lang string
		list []string
		err  error
	}
	doneMsg struct {
		text string
		err  error
	}
	tickMsg struct{}
)

type menu struct {
	manager       *versions.Manager
	logFile       string
	installed     map[string][]versions.Version
	available     map[string][]string // language -> versions, newest first
	lang          int                 // row in the language list
	open          bool                // shows the versions of lang
	row           int                 // row in the version list
	filter        textinput.Model
	busy          string // like "installing node 24.1.0"
	removing      string // version that waits for y or n
	leaving       bool
	message       string
	width, height int
}

func showMenu(manager *versions.Manager) error {
	dir, err := system.StateDir()
	if err != nil {
		return err
	}
	_, err = tea.NewProgram(newMenu(manager, system.LogFile(dir, "versions"))).Run()
	return err
}

func newMenu(manager *versions.Manager, logFile string) menu {
	filter := textinput.New()
	filter.Prompt = "/"
	filter.Placeholder = "version"
	return menu{manager: manager, logFile: logFile, filter: filter,
		installed: map[string][]versions.Version{}, available: map[string][]string{}}
}

func (m menu) Init() tea.Cmd { return m.loadInstalled }

func (m menu) loadInstalled() tea.Msg {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	all, err := m.manager.Installed(ctx)
	return installedMsg{all: all, err: err}
}

func (m menu) loadAvailable(lang string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		list, err := m.manager.Available(ctx, lang)
		return availableMsg{lang: lang, list: list, err: err}
	}
}

func (m menu) language() versions.Language { return versions.Languages[m.lang] }

// rows are the versions that match the filter, installed ones first
func (m menu) rows() []string {
	id, want := m.language().ID, strings.TrimSpace(m.filter.Value())
	var out []string
	for _, v := range m.installed[id] {
		if strings.HasPrefix(v.Version, want) {
			out = append(out, v.Version)
		}
	}
	for _, v := range m.available[id] {
		if _, have := m.find(v); !have && strings.HasPrefix(v, want) {
			out = append(out, v)
		}
	}
	return out
}

// find returns the installed version, if there is one
func (m menu) find(version string) (versions.Version, bool) {
	for _, v := range m.installed[m.language().ID] {
		if v.Version == version {
			return v, true
		}
	}
	return versions.Version{}, false
}

// run does one change at a time in the background
func (m menu) run(doing, done string, do func(context.Context, *versions.Manager) error) (tea.Model, tea.Cmd) {
	if m.busy != "" {
		m.message = "still " + m.busy
		return m, nil
	}
	m.busy = doing
	return m, tea.Batch(tick(), func() tea.Msg {
		if err := do(context.Background(), m.manager); err != nil {
			// mise explains it in the log, other errors speak for themselves
			if _, exited := errors.AsType[*exec.ExitError](err); exited {
				err = errors.New(versions.Problem(m.logFile))
			}
			return doneMsg{err: err}
		}
		return doneMsg{text: done}
	})
}

// logged opens the log file for one step, a real file so nothing breaks when uma leaves
func (m menu) logged(do func(io.Writer) error) error {
	log, err := system.OpenLog(m.logFile)
	if err != nil {
		return err
	}
	defer log.Close()
	return do(log)
}

// tick redraws the last log line while something runs
func tick() tea.Cmd {
	return tea.Tick(300*time.Millisecond, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m menu) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case tickMsg:
		if m.busy != "" {
			return m, tick()
		}
		return m, nil
	case installedMsg:
		if msg.err != nil {
			m.message = ui.OneLine(msg.err.Error())
			return m, nil
		}
		m.installed = msg.all
		return m, nil
	case availableMsg:
		if msg.err != nil {
			m.message = ui.OneLine(msg.err.Error())
			return m, nil
		}
		m.available[msg.lang] = msg.list
		return m, nil
	case doneMsg:
		m.busy, m.message = "", msg.text
		if msg.err != nil {
			m.message = ui.OneLine(msg.err.Error())
		}
		if m.leaving {
			return m, tea.Quit
		}
		return m, m.loadInstalled
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m.quit()
		}
		switch {
		case !m.open:
			return m.languageKey(msg)
		case m.filter.Focused():
			return m.filterKey(msg)
		default:
			return m.versionKey(msg)
		}
	}
	var cmd tea.Cmd
	m.filter, cmd = m.filter.Update(msg)
	return m, cmd
}

// quit lets a running install finish first, a second press leaves now
func (m menu) quit() (tea.Model, tea.Cmd) {
	if m.busy != "" && !m.leaving {
		m.leaving = true
		return m, nil
	}
	return m, tea.Quit
}

func (m menu) languageKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "esc":
		return m.quit()
	case "up", "k":
		m.lang = max(0, m.lang-1)
	case "down", "j":
		m.lang = min(len(versions.Languages)-1, m.lang+1)
	case "enter", "space":
		m.open, m.row, m.message = true, 0, ""
		m.filter.Reset()
		if len(m.available[m.language().ID]) == 0 {
			return m, m.loadAvailable(m.language().ID)
		}
	}
	return m, nil
}

func (m menu) filterKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.filter.Reset()
		m.filter.Blur()
		return m, nil
	case "enter":
		m.filter.Blur()
		return m, nil
	}
	var cmd tea.Cmd
	m.filter, cmd = m.filter.Update(msg)
	m.row = 0
	return m, cmd
}

func (m menu) versionKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	m.message = ""
	rows, lang := m.rows(), m.language()

	// the question about removing takes the next key
	if m.removing != "" {
		version := m.removing
		m.removing = ""
		if msg.String() != "y" {
			m.message = "nothing was removed"
			return m, nil
		}
		return m.run("removing "+lang.Name+" "+version, lang.Name+" "+version+" removed", func(ctx context.Context, mise *versions.Manager) error {
			return m.logged(func(log io.Writer) error { return mise.Remove(ctx, lang.ID, version, log) })
		})
	}

	switch msg.String() {
	case "q", "esc":
		m.open = false
		return m, nil
	case "up", "k":
		m.row = max(0, m.row-1)
		return m, nil
	case "down", "j":
		m.row = max(0, min(len(rows)-1, m.row+1))
		return m, nil
	case "/":
		return m, m.filter.Focus()
	}

	// the keys below need a version
	if m.row >= len(rows) {
		return m, nil
	}
	version := rows[m.row]
	_, have := m.find(version)
	switch msg.String() {
	case "enter", "space":
		doing := "installing "
		if have {
			doing = "switching to "
		}
		return m.run(doing+lang.Name+" "+version, "now using "+lang.Name+" "+version, func(ctx context.Context, mise *versions.Manager) error {
			return m.logged(func(log io.Writer) error { return mise.Use(ctx, lang.ID, version, "", log) })
		})
	case "x":
		if !have {
			m.message = version + " is not installed"
			return m, nil
		}
		m.removing = version
	}
	return m, nil
}

func (m menu) View() tea.View {
	content := ""
	if m.open {
		content = m.versionList()
	} else {
		content = m.languageList()
	}
	view := tea.NewView(content)
	view.AltScreen = true
	return view
}

func (m menu) languageList() string {
	var body []string
	for i, lang := range versions.Languages {
		note := ""
		if other := lang.OtherManager(); other != "" {
			note = "  " + ui.Warn.Render("you also have "+other)
		}
		body = append(body, ui.Cursor(i == m.lang)+ui.Cell(lang.Name, 10)+ui.Dim.Render(summary(m.installed[lang.ID]))+note)
	}
	header := []string{ui.Title.Render("uma versions"), ""}
	return ui.Page(m.width, m.height, header, body, m.footer(ui.Help("enter", "show versions", "q", "quit")), m.lang)
}

func (m menu) versionList() string {
	rows := m.rows()
	var body []string
	for i, version := range rows {
		state := ""
		if v, have := m.find(version); have {
			state = "installed"
			if v.Active {
				state = ui.Good.Render("in use")
			}
		}
		body = append(body, ui.Cursor(i == m.row)+ui.Cell(version, 18)+state)
	}
	if len(m.available[m.language().ID]) == 0 && m.message == "" {
		body = append(body, "  "+ui.Dim.Render("loading versions…"))
	} else if len(rows) == 0 {
		body = append(body, "  "+ui.Dim.Render("no version matches"))
	}
	search := ""
	if m.filter.Focused() || m.filter.Value() != "" {
		search = m.filter.View()
	}
	header := []string{ui.Title.Render("uma versions") + " " + ui.Header.Render(m.language().Name), search}
	help := ui.Help("enter", "use", "x", "remove", "/", "find", "esc", "back")
	if m.filter.Focused() {
		help = ui.Help("type", "a version", "enter", "use filter", "esc", "clear")
	}
	return ui.Page(m.width, m.height, header, body, m.footer(help), m.row)
}

func (m menu) footer(help string) []string {
	line := ui.Warn.Render(m.message)
	switch {
	case m.removing != "":
		line = ui.Bad.Render("Remove " + m.language().Name + " " + m.removing + "? y/n")
	case m.leaving:
		line = ui.Warn.Render("Finishing first, press ctrl+c again to leave it to the background.")
	case m.busy != "":
		line = ui.Warn.Render(m.busy+"… ") + ui.Dim.Render(ui.OneLine(system.LastLine(m.logFile)))
	}
	return []string{"", line, help}
}
