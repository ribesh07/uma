package ui

import (
	"os"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-isatty"
)

// colours from the terminal theme, so uma fits light and dark screens
var (
	Title  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("6"))
	Header = lipgloss.NewStyle().Bold(true)
	Dim    = lipgloss.NewStyle().Faint(true)
	Good   = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	Warn   = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	Bad    = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	Link   = lipgloss.NewStyle().Underline(true).Foreground(lipgloss.Color("4"))
)

// Interactive tells if uma can show a menu
func Interactive() bool {
	return isatty.IsTerminal(os.Stdin.Fd()) && isatty.IsTerminal(os.Stdout.Fd())
}

// Cursor is the marker in front of a row
func Cursor(active bool) string {
	if active {
		return Title.Render("> ")
	}
	return "  "
}

// Dot shows if something is running
func Dot(running bool) string {
	if running {
		return Good.Render("●")
	}
	return Dim.Render("○")
}

// Cell cuts or pads text to an exact width
func Cell(text string, width int) string {
	text = ansi.Truncate(text, width, "…")
	return text + strings.Repeat(" ", max(0, width-ansi.StringWidth(text)))
}

// Fit cuts one line to the screen width
func Fit(line string, width int) string {
	if width <= 0 {
		return line
	}
	return ansi.Truncate(line, width, "…")
}

// Window returns the part of lines that fits, with the cursor line visible
func Window(lines []string, cursor, height int) []string {
	if height <= 0 || len(lines) <= height {
		return lines
	}
	start := min(max(0, cursor-height/2), len(lines)-height)
	return lines[start : start+height]
}

// Help renders key hints: Help("space", "start/stop", "q", "quit")
func Help(pairs ...string) string {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, Header.Render(pairs[i])+" "+Dim.Render(pairs[i+1]))
	}
	return strings.Join(parts, Dim.Render("  ·  "))
}

// Page puts header, body and footer on one screen and cuts long lines
func Page(width, height int, header, body, footer []string, cursor int) string {
	room := height - len(header) - len(footer)
	if height > 0 {
		room = max(1, room)
	}
	lines := append(append(append([]string{}, header...), Window(body, cursor, room)...), footer...)
	for i := range lines {
		lines[i] = Fit(lines[i], width)
	}
	return strings.Join(lines, "\n")
}

// OneLine flattens an error so it fits in the footer
func OneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}
