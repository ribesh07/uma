package uninstall

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"charm.land/lipgloss/v2"
	"github.com/ribesh07/uma/internal/catalog"
	"github.com/ribesh07/uma/internal/installer"
	"github.com/ribesh07/uma/internal/system"
	"github.com/ribesh07/uma/internal/ui"
	"github.com/ribesh07/uma/internal/versions"
	"github.com/spf13/cobra"
)

type Module struct{}

type options struct {
	onSystem bool
	data     bool
	yes      bool
}

func (Module) Command() *cobra.Command {
	var opts options
	cmd := &cobra.Command{
		Use:   "uninstall [name...]",
		Short: "Remove tools and services that uma installed",
		Long: `Remove tools and services that uma installed.

Things that were on this machine before uma are never listed or removed.
The data of a database is kept unless you ask to delete it.`,
		Example: `  uma uninstall
  uma uninstall node redis
  uma uninstall postgres --data`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(cmd.Context(), args, opts)
		},
	}
	cmd.Flags().BoolVar(&opts.onSystem, "system", false, "the database on the system, not the one in Docker")
	cmd.Flags().BoolVar(&opts.data, "data", false, "also delete the data, this cannot be undone")
	cmd.Flags().BoolVarP(&opts.yes, "yes", "y", false, "do not ask")
	return cmd
}

func run(ctx context.Context, names []string, opts options) error {
	e, err := newEnv(ctx)
	if err != nil {
		return err
	}
	lock, err := system.Lock(system.SetupLock(e.dir))
	if err != nil {
		return err
	}
	defer lock.Close()

	items, err := e.find(ctx)
	if err != nil {
		return err
	}
	var selected []item
	switch {
	case len(names) > 0:
		selected, err = choose(items, names, opts.onSystem, opts.data)
	case len(items) == 0:
		fmt.Println("uma has not installed anything on this machine.")
		return nil
	case !ui.Interactive():
		return errors.New("no terminal for the menu, name what to remove")
	default:
		selected, err = pick(items)
	}
	if err != nil || len(selected) == 0 {
		return err
	}

	if err := e.preview(selected); err != nil {
		return err
	}
	if !opts.yes && !confirm(selected) {
		return errors.New("nothing was removed")
	}
	return e.removeAll(ctx, selected)
}

// preview shows the full effect, also what the package manager would remove with it
func (e env) preview(selected []item) error {
	fmt.Println("This will:")
	var packages, ids []string
	for _, it := range selected {
		style := lipgloss.NewStyle()
		if it.deleteData {
			style = ui.Bad
		}
		lipgloss.Printf("  %s %s\n", ui.Cell(it.name, 16), style.Render(it.effect()))
		if len(it.packages) > 0 {
			packages, ids = append(packages, it.packages...), append(ids, it.id)
		}
	}
	fmt.Println()
	if len(packages) == 0 {
		return nil
	}

	if system.NeedsSudo(e.pm) {
		if err := system.AskSudo(); err != nil {
			return fmt.Errorf("sudo login failed: %w", err)
		}
	}
	packages = catalog.WithLeftovers(e.pm, e.dir, ids, packages)
	args := catalog.RemoveArgs(e.pm, packages, true)
	fmt.Printf("%s would do this:\n", e.pm)
	// the exit code differs between package managers, the text is what matters
	out, _ := exec.Command(args[0], args[1:]...).CombinedOutput()
	lipgloss.Println(ui.Dim.Render(shortPreview(string(out))))
	fmt.Println()
	return nil
}

// shortPreview turns the long apt lines "Remv nodejs [20.19] [...]" into a list of names
func shortPreview(out string) string {
	var names []string
	for _, line := range strings.Split(out, "\n") {
		if fields := strings.Fields(line); len(fields) > 1 && fields[0] == "Remv" {
			names = append(names, fields[1])
		}
	}
	if len(names) == 0 {
		return strings.TrimSpace(out) // other package managers are short already
	}
	return fmt.Sprintf("remove %d packages: %s", len(names), strings.Join(names, " "))
}

// confirm asks harder when data is lost
func confirm(selected []item) bool {
	for _, it := range selected {
		if it.deleteData {
			return ui.ConfirmWord("Deleted data cannot be restored.", "delete")
		}
	}
	return ui.Confirm("Remove?")
}

// removeAll removes one item after the other, Ctrl+C stops after the current one
func (e env) removeAll(ctx context.Context, selected []item) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	store, err := installer.OpenStore(filepath.Join(e.dir, "setup.json"))
	if err != nil {
		return err
	}

	failed := 0
	for _, it := range selected {
		if ctx.Err() != nil {
			return errors.New("stopped, the rest was not removed")
		}
		if err := e.remove(it); err != nil {
			failed++
			lipgloss.Printf("  %s %s: %s\n", ui.Bad.Render("✗"), it.name, ui.OneLine(err.Error()))
			continue
		}
		lipgloss.Printf("  %s %s removed\n", ui.Good.Render("✓"), it.name)
		// uma init must not offer it as unfinished
		if err := store.Forget(it.id, it.service != nil); err != nil {
			return err
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d could not be removed", failed, len(selected))
	}
	return nil
}

// remove takes no ctx, a step that started always finishes
func (e env) remove(it item) error {
	logFile := system.LogFile(e.dir, "remove-"+it.id)
	switch {
	case it.service != nil:
		return e.manager.Remove(context.Background(), *it.service, it.deleteData)

	case it.manager:
		log, err := system.OpenLog(logFile)
		if err != nil {
			return err
		}
		defer log.Close()
		return versions.Uninstall(context.Background(), e.dir, log)
	}

	packages := catalog.WithLeftovers(e.pm, e.dir, []string{it.id}, it.packages)
	command := strings.Join(catalog.RemoveArgs(e.pm, packages, false), " ")
	if err := system.RunScript(command, logFile, system.PackageLock(e.dir)); err != nil {
		return fmt.Errorf("%s (log: %s)", system.LastLine(logFile), logFile)
	}
	return catalog.ForgetRecord(e.dir, it.id)
}
