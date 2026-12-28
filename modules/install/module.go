package install

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"charm.land/lipgloss/v2"
	"github.com/ribesh07/uma/internal/installer"
	"github.com/ribesh07/uma/internal/system"
	"github.com/ribesh07/uma/internal/ui"
	"github.com/ribesh07/uma/modules/setup"
	"github.com/spf13/cobra"
)

type Module struct{}

func (Module) Command() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Install everything uma needs: Docker, Compose, version manager, libraries",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(cmd.Context(), yes)
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask")
	return cmd
}

func run(ctx context.Context, yes bool) error {
	if runtime.GOOS == "windows" {
		return errors.New("uma install works on Linux and macOS, on Windows run it inside WSL")
	}
	// sudo would set up the root account, not the user's own
	if user := os.Getenv("SUDO_USER"); system.IsRoot() && user != "" && user != "root" {
		return errors.New("run uma install without sudo, it asks for the password when needed")
	}
	dir, err := system.StateDir()
	if err != nil {
		return err
	}
	lock, err := system.Lock(system.SetupLock(dir))
	if err != nil {
		return err
	}
	defer lock.Close()

	// show everything first, then one question for all of it
	missing := show(findNeeds(ctx, dir))
	if len(missing) == 0 {
		fmt.Println("Everything uma needs is here.")
		return nil
	}
	if !yes && !ui.Interactive() {
		return errors.New("nothing was changed, use --yes to install without a question")
	}
	if !yes && !ui.Confirm("Install all of it now?") {
		fmt.Println("Nothing was changed. Run uma install when you want it.")
		return nil
	}

	var jobs []installer.Job
	sudo := false
	for _, n := range missing {
		sudo = sudo || n.sudo
		jobs = append(jobs, installer.Job{
			ID: n.id, Name: n.name, Installed: func() bool { return false }, Run: n.fix,
		})
	}
	if sudo {
		if err := system.AskSudo(); err != nil {
			return fmt.Errorf("sudo login failed: %w", err)
		}
		sudoCtx, stop := context.WithCancel(ctx)
		defer stop()
		go system.KeepSudo(sudoCtx)
	}

	// its own file, so an unfinished uma init is not forgotten
	store, err := installer.OpenStore(filepath.Join(dir, "install.json"))
	if err != nil {
		return err
	}
	logFile := func(id string) string { return system.LogFile(dir, id) }
	rows, err := setup.Execute(ctx, jobs, store, logFile)
	if err != nil {
		return err
	}
	return setup.Report(rows, nil, logFile, "uma install")
}

// show prints every need and returns the ones to install
func show(needs []need) []need {
	var missing []need
	fmt.Println("uma needs:")
	for _, n := range needs {
		icon := ui.Good.Render("✓")
		if n.fix != nil {
			icon = ui.Bad.Render("✗")
			missing = append(missing, n)
		}
		lipgloss.Printf("  %s %s %s\n", icon, ui.Cell(n.name, 18), ui.Dim.Render(n.text))
	}
	fmt.Println()
	return missing
}
