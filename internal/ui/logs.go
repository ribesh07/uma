package ui

import (
	"bufio"
	"context"
	"io"
	"os"
	"os/exec"
	"strings"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// maxLogLines keeps memory small when a container logs a lot
const maxLogLines = 2000

// LogView shows the live output of a command
type LogView struct {
	title  string
	view   viewport.Model
	lines  []string
	feed   chan string
	cancel context.CancelFunc
	ended  bool
}

// logMsg carries new lines, feed tells which view they belong to
type logMsg struct {
	feed  chan string
	lines []string
	ended bool
}

// OpenLogs starts the command and returns the view
func OpenLogs(title string, build func(context.Context) *exec.Cmd, width, height int) (*LogView, tea.Cmd) {
	ctx, cancel := context.WithCancel(context.Background())
	l := &LogView{title: title, view: viewport.New(), feed: make(chan string, 256), cancel: cancel}
	l.view.SoftWrap = true
	l.Resize(width, height)
	go readLines(ctx, build(ctx), l.feed)
	return l, waitLogs(l.feed)
}

// readLines sends each output line to the feed, and closes it at the end
func readLines(ctx context.Context, cmd *exec.Cmd, feed chan<- string) {
	defer close(feed)
	send := func(line string) bool {
		select {
		case feed <- line:
			return true
		case <-ctx.Done():
			return false
		}
	}

	r, w, err := os.Pipe()
	if err != nil {
		send(err.Error())
		return
	}
	defer r.Close()
	cmd.Stdout, cmd.Stderr = w, w
	err = cmd.Start()
	w.Close()
	if err != nil {
		send(err.Error())
		return
	}

	reader := bufio.NewReader(r)
	for {
		line, err := reader.ReadString('\n')
		if line != "" && !send(cleanLine(line)) {
			break
		}
		if err != nil {
			if err != io.EOF {
				send(err.Error())
			}
			break
		}
	}
	// the exit code only says that the view was closed or the container ended
	_ = cmd.Wait()
}

// cleanLine removes codes that could break the screen
func cleanLine(line string) string {
	line = strings.TrimRight(ansi.Strip(line), "\r\n")
	line = strings.ReplaceAll(line, "\t", "    ")
	return strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return -1
		}
		return r
	}, line)
}

// waitLogs waits for one line, then takes everything that is ready
func waitLogs(feed chan string) tea.Cmd {
	return func() tea.Msg {
		line, ok := <-feed
		if !ok {
			return logMsg{feed: feed, ended: true}
		}
		lines := []string{line}
		for len(lines) < 500 {
			select {
			case line, ok := <-feed:
				if !ok {
					return logMsg{feed: feed, lines: lines, ended: true}
				}
				lines = append(lines, line)
			default:
				return logMsg{feed: feed, lines: lines}
			}
		}
		return logMsg{feed: feed, lines: lines}
	}
}

// Resize fits the view to the screen
func (l *LogView) Resize(width, height int) {
	l.view.SetWidth(width)
	l.view.SetHeight(max(1, height-4))
}

// Close stops the command behind the view
func (l *LogView) Close() {
	l.cancel()
}

// Update handles new lines and scrolling
func (l *LogView) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case logMsg:
		// late lines from a view that was closed
		if msg.feed != l.feed {
			return nil
		}
		follow := l.view.AtBottom()
		l.lines = append(l.lines, msg.lines...)
		if extra := len(l.lines) - maxLogLines; extra > 0 {
			l.lines = append([]string{}, l.lines[extra:]...)
		}
		l.view.SetContentLines(l.lines)
		if follow {
			l.view.GotoBottom()
		}
		if msg.ended {
			l.ended = true
			return nil
		}
		return waitLogs(l.feed)

	case tea.KeyPressMsg:
		switch msg.String() {
		case "g", "home":
			l.view.GotoTop()
			return nil
		case "G", "end":
			l.view.GotoBottom()
			return nil
		}
	}
	var cmd tea.Cmd
	l.view, cmd = l.view.Update(msg)
	return cmd
}

// View draws the logs
func (l *LogView) View() string {
	state := Good.Render("live")
	switch {
	case l.ended:
		state = Dim.Render("ended")
	case !l.view.AtBottom():
		state = Warn.Render("paused, press G to follow")
	}
	body := l.view.View()
	if len(l.lines) == 0 {
		body = Dim.Render("no logs yet") + strings.Repeat("\n", max(0, l.view.Height()-1))
	}
	return strings.Join([]string{
		Fit(Title.Render("logs ")+Header.Render(l.title)+"  "+state, l.view.Width()),
		"", body,
		Fit(Help("↑/↓", "scroll", "g/G", "top/bottom", "esc", "back"), l.view.Width()),
	}, "\n")
}
