package doctor

import (
	"context"
	"errors"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/ribesh07/uma/internal/ui"
	"github.com/spf13/cobra"
)

type Module struct{}

func (Module) Command() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Check this machine for problems, changes nothing",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(cmd.Context())
		},
	}
}

// run starts every check at once and prints the results in order
func run(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	worst := good
	for _, group := range groups() {
		lipgloss.Println(ui.Header.Render(group.name))
		for _, answer := range startAll(ctx, group.checks) {
			for _, r := range <-answer {
				worst = max(worst, r.level)
				printResult(r)
			}
		}
		lipgloss.Println()
	}

	switch worst {
	case bad:
		return errors.New("some checks failed, see the → lines above")
	case warn:
		lipgloss.Println("Works, with a few things to look at.")
	default:
		lipgloss.Println("Everything looks good.")
	}
	return nil
}

// startAll gives every check its own goroutine and channel
func startAll(ctx context.Context, checks []check) []<-chan []result {
	var answers []<-chan []result
	for _, do := range checks {
		// room for one answer, so a goroutine never waits for the reader
		answer := make(chan []result, 1)
		go func() { answer <- do(ctx) }()
		answers = append(answers, answer)
	}
	return answers
}

func printResult(r result) {
	icon := ui.Good.Render("✓")
	switch r.level {
	case info:
		icon = ui.Dim.Render("·")
	case warn:
		icon = ui.Warn.Render("!")
	case bad:
		icon = ui.Bad.Render("✗")
	}
	lipgloss.Println("  " + icon + " " + ui.Cell(r.name, 16) + r.text)
	if r.fix != "" {
		lipgloss.Println("    " + ui.Cell("", 16) + ui.Dim.Render("→ "+r.fix))
	}
}
