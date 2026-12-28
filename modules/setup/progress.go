package setup

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/ribesh07/uma/internal/installer"
	"github.com/ribesh07/uma/internal/system"
	"github.com/ribesh07/uma/internal/ui"
)

// Row is the live state of one job
type Row struct {
	ID     string
	Name   string
	Status installer.Status
	Err    error
}

// eventMsg and doneMsg come from the installer channel
type (
	eventMsg installer.Event
	doneMsg  struct{}
)

type progress struct {
	rows     []Row
	events   <-chan installer.Event
	stop     context.CancelFunc
	logFile  func(id string) string
	spin     spinner.Model
	stopping bool
	width    int
}

func newRows(jobs []installer.Job) []Row {
	rows := make([]Row, len(jobs))
	for i, job := range jobs {
		rows[i] = Row{ID: job.ID, Name: job.Name, Status: installer.Pending}
	}
	return rows
}

func apply(rows []Row, e installer.Event) {
	for i := range rows {
		if rows[i].ID == e.ID {
			rows[i].Status, rows[i].Err = e.Status, e.Err
		}
	}
}

// showProgress draws the install until it ends or the user leaves
func showProgress(jobs []installer.Job, events <-chan installer.Event, stop context.CancelFunc, logFile func(string) string) ([]Row, error) {
	m := progress{
		rows: newRows(jobs), events: events, stop: stop, logFile: logFile,
		spin: spinner.New(spinner.WithSpinner(spinner.Dot), spinner.WithStyle(ui.Title)),
	}
	final, err := tea.NewProgram(m).Run()
	// a signal is the same as leaving now
	if errors.Is(err, tea.ErrInterrupted) || errors.Is(err, tea.ErrProgramKilled) {
		err = nil
	}
	if last, ok := final.(progress); ok {
		m = last
	}
	return m.rows, err
}

// next waits for one event from the workers
func (m progress) next() tea.Msg {
	event, open := <-m.events
	if !open {
		return doneMsg{}
	}
	return eventMsg(event)
}

func (m progress) Init() tea.Cmd {
	return tea.Batch(m.next, m.spin.Tick)
}

func (m progress) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
	case eventMsg:
		apply(m.rows, installer.Event(msg))
		return m, m.next
	case doneMsg:
		return m, tea.Quit
	case tea.KeyPressMsg:
		if key := msg.String(); key == "ctrl+c" || key == "q" {
			// second press: leave, the current step goes on in the background
			if m.stopping {
				return m, tea.Quit
			}
			m.stopping = true
			m.stop()
		}
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m progress) View() tea.View {
	finished := 0
	var body []string
	for _, r := range m.rows {
		icon, detail := ui.Dim.Render("·"), ui.Dim.Render("waiting")
		switch r.Status {
		case installer.Running:
			icon = strings.TrimSpace(m.spin.View())
			detail = ui.Dim.Render(ui.OneLine(system.LastLine(m.logFile(r.ID))))
		case installer.Done:
			icon, detail = ui.Good.Render("✓"), "done"
		case installer.Skipped:
			icon, detail = ui.Good.Render("✓"), ui.Dim.Render("already installed")
		case installer.Failed:
			icon, detail = ui.Bad.Render("✗"), ui.Bad.Render(ui.OneLine(r.Err.Error()))
		}
		if r.Status != installer.Pending && r.Status != installer.Running {
			finished++
		}
		body = append(body, "  "+icon+" "+ui.Cell(r.Name, 18)+detail)
	}

	header := []string{ui.Title.Render("Installing") + ui.Dim.Render(fmt.Sprintf("  %d of %d", finished, len(m.rows))), ""}
	footer := []string{"", ui.Help("ctrl+c", "stop after this step")}
	if m.stopping {
		footer = []string{"", ui.Warn.Render("Finishing the current step.") + " " + ui.Help("ctrl+c", "leave it to the background")}
	}
	return tea.NewView(ui.Page(m.width, 0, header, body, footer, 0) + "\n")
}

// printProgress is the simple version for scripts and CI
func printProgress(ctx context.Context, jobs []installer.Job, events <-chan installer.Event) []Row {
	rows := newRows(jobs)
	quiet := context.AfterFunc(ctx, func() { fmt.Println("stopping after the current step") })
	defer quiet()
	for e := range events {
		apply(rows, e)
		fmt.Printf("%s: %s\n", e.ID, e.Status)
	}
	return rows
}
