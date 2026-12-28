package setup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"

	"charm.land/lipgloss/v2"
	"github.com/ribesh07/uma/internal/installer"
	"github.com/ribesh07/uma/internal/system"
	"github.com/ribesh07/uma/internal/ui"
	"github.com/spf13/cobra"
)

type Module struct{}

type options struct {
	tools    []string
	onSystem bool
	dryRun   bool
}

func (Module) Command() *cobra.Command {
	var opts options
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Pick and install languages, tools and databases",
		Example: `  uma init
  uma init --tools node,python,postgres
  uma init --tools postgres --system
  uma init --tools docker --dry-run`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(cmd.Context(), opts)
		},
	}
	cmd.Flags().StringSliceVar(&opts.tools, "tools", nil, "install these without the menu: "+toolIDs())
	cmd.Flags().BoolVar(&opts.onSystem, "system", false, "install databases on the system instead of in Docker")
	cmd.Flags().BoolVar(&opts.dryRun, "dry-run", false, "show what would run, change nothing")
	return cmd
}

func run(ctx context.Context, opts options) error {
	if runtime.GOOS == "windows" {
		return errors.New("uma init works on Linux and macOS, on Windows run it inside WSL")
	}
	dir, err := system.StateDir()
	if err != nil {
		return err
	}

	// a dry run only reads, so it needs no lock
	if !opts.dryRun {
		lock, err := system.Lock(system.SetupLock(dir))
		if err != nil {
			return err
		}
		defer lock.Close()
	}
	store, err := installer.OpenStore(filepath.Join(dir, "setup.json"))
	if err != nil {
		return err
	}
	// without a package manager, Docker databases can still work
	pm, pmErr := system.DetectPackageManager()

	choices, err := choose(opts, pm, store)
	if err != nil || len(choices) == 0 {
		return err
	}
	p := plan{pm: pm, dir: dir, choices: addDocker(choices), left: store.Unfinished()}
	if pmErr != nil && p.usesPackages() {
		return pmErr
	}
	if opts.dryRun {
		return p.print()
	}

	// ask for the password now, never in the middle of an install
	if p.needsSudo() {
		fmt.Println("Installing system packages with sudo.")
		if err := system.AskSudo(); err != nil {
			return fmt.Errorf("sudo login failed: %w", err)
		}
		sudoCtx, stopSudo := context.WithCancel(ctx)
		defer stopSudo()
		go system.KeepSudo(sudoCtx)
	}
	rows, err := Execute(ctx, p.jobs(), store, p.logFile)
	if err != nil {
		return err
	}
	return p.summary(rows)
}

// choose reads the selection from flags or from the menu
func choose(opts options, pm system.PackageManager, store *installer.Store) ([]choice, error) {
	if len(opts.tools) > 0 {
		return parseTools(opts.tools, pm, opts.onSystem)
	}
	if !ui.Interactive() {
		return nil, errors.New("no terminal for the menu, use --tools with: " + toolIDs())
	}
	return pick(pm, store.Unfinished(), opts.onSystem)
}

// Execute runs jobs on screen and returns how each one ended
func Execute(ctx context.Context, jobs []installer.Job, store *installer.Store, logFile func(string) string) ([]Row, error) {
	// the first signal stops after the current step, the second one exits
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	context.AfterFunc(ctx, stop)

	workCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	events, err := installer.Start(workCtx, jobs, store)
	if err != nil {
		return nil, fmt.Errorf("save progress: %w", err)
	}

	var result []Row
	if ui.Interactive() {
		result, err = showProgress(jobs, events, cancel, logFile)
	} else {
		result = printProgress(ctx, jobs, events)
	}
	if err != nil {
		return nil, err
	}
	if err := store.SaveError(); err != nil {
		lipgloss.Println(ui.Warn.Render("progress could not be saved: " + err.Error()))
	}
	return result, nil
}
