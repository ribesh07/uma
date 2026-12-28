package versions

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/ribesh07/uma/internal/system"
	"github.com/ribesh07/uma/internal/ui"
	"github.com/ribesh07/uma/internal/versions"
	"github.com/spf13/cobra"
)

type Module struct{}

func (Module) Command() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "versions",
		Short: "Install and switch versions of Node.js, Python, Go and Java",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			manager, err := versions.Find()
			if !ui.Interactive() {
				if err != nil {
					return err
				}
				return printInstalled(cmd.Context(), manager)
			}
			// the first run sets everything up
			if errors.Is(err, versions.ErrNotReady) {
				manager, err = setup(cmd.Context(), false)
			}
			if err != nil {
				return err
			}
			return showMenu(manager)
		},
	}

	var here, yes bool
	use := &cobra.Command{
		Use:     "use <language@version>",
		Short:   "Switch to a version, and install it if needed",
		Example: "  uma versions use node@24\n  uma versions use python@3.13 --here",
		Args:    cobra.ExactArgs(1),
		RunE: withVersion(func(ctx context.Context, m *versions.Manager, lang versions.Language, version string) error {
			dir := ""
			if here {
				var err error
				if dir, err = os.Getwd(); err != nil {
					return err
				}
			}
			if err := m.Use(ctx, lang.ID, version, dir, os.Stderr); err != nil {
				if lang.ID == "node" && !versions.HasNodeLibraries() {
					return errors.New("a system library for Node.js is missing, run: uma install")
				}
				return fmt.Errorf("could not switch %s: %w", lang.Name, err)
			}
			if !versions.Active() {
				fmt.Println("Open a new terminal to use it. If it is still the old one, run: uma versions setup")
			}
			return nil
		}),
	}
	use.Flags().BoolVar(&here, "here", false, "only for this folder, writes mise.toml")

	setupCmd := &cobra.Command{
		Use:   "setup",
		Short: "Download the version manager and connect it to your shell",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			_, err := setup(cmd.Context(), yes)
			return err
		},
	}
	setupCmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask")

	cmd.AddCommand(use, setupCmd,
		&cobra.Command{
			Use:   "remove <language@version>",
			Short: "Delete an installed version",
			Args:  cobra.ExactArgs(1),
			RunE: withVersion(func(ctx context.Context, m *versions.Manager, lang versions.Language, version string) error {
				return m.Remove(ctx, lang.ID, version, os.Stderr)
			}),
		},
		&cobra.Command{
			Use:   "list <language>",
			Short: "Show the versions you can install, newest first",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				lang, err := versions.FindLanguage(args[0])
				if err != nil {
					return err
				}
				manager, err := versions.Find()
				if err != nil {
					return err
				}
				list, err := manager.Available(cmd.Context(), lang.ID)
				if err != nil {
					return err
				}
				fmt.Println(strings.Join(list, "\n"))
				return nil
			},
		},
	)
	return cmd
}

// withVersion splits node@24 and finds the manager
func withVersion(do func(context.Context, *versions.Manager, versions.Language, string) error) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		id, version, ok := strings.Cut(args[0], "@")
		if !ok || version == "" {
			return fmt.Errorf("write it like node@24, not %q", args[0])
		}
		lang, err := versions.FindLanguage(id)
		if err != nil {
			return err
		}
		manager, err := versions.Find()
		if err != nil {
			return err
		}
		return do(cmd.Context(), manager, lang, version)
	}
}

// setup downloads mise if it is missing, then offers the shell line
func setup(ctx context.Context, yes bool) (*versions.Manager, error) {
	manager, err := versions.Find()
	if errors.Is(err, versions.ErrNotReady) {
		fmt.Println("uma uses mise to install language versions: https://mise.jdx.dev")
		if !yes && !ui.Confirm("Download it to ~/.local/bin (about 80 MB)?") {
			return nil, errors.New("nothing was changed, use --yes to skip the question")
		}
		manager, err = install(ctx)
	}
	if err != nil {
		return nil, err
	}

	file, line, err := manager.ShellSetup()
	if err != nil {
		return nil, err
	}
	if versions.Active() || versions.HasShellLine(file, line) {
		fmt.Println("Ready. If a version does not change, open a new terminal.")
		return manager, nil
	}
	fmt.Printf("\nTo use the versions you pick, your shell needs this line in %s:\n", file)
	lipgloss.Println("  " + ui.Dim.Render(line))
	if !yes && !ui.Confirm("Add it for you?") {
		fmt.Println("Not added. You can add the line yourself.")
		return manager, nil
	}
	if err := versions.AddShellLine(file, line); err != nil {
		return nil, err
	}
	fmt.Println("Added. It works in every new terminal.")
	return manager, nil
}

func install(ctx context.Context) (*versions.Manager, error) {
	dir, err := system.StateDir()
	if err != nil {
		return nil, err
	}
	manager, err := versions.Install(ctx, dir, func(percent int) {
		// one line that updates, or nothing in a script
		if ui.Interactive() {
			fmt.Printf("\rDownloading %d%%", percent)
		}
	})
	if err != nil {
		fmt.Println()
		return nil, err
	}
	fmt.Println("\rDownloaded and checked.")
	return manager, nil
}

func printInstalled(ctx context.Context, m *versions.Manager) error {
	installed, err := m.Installed(ctx)
	if err != nil {
		return err
	}
	for _, lang := range versions.Languages {
		fmt.Printf("%s %s\n", ui.Cell(lang.Name, 10), summary(installed[lang.ID]))
	}
	return nil
}

// summary is like "24.1.0 in use, also 22.5.0"
func summary(list []versions.Version) string {
	var active, rest []string
	for _, v := range list {
		if v.Active {
			active = append(active, v.Version)
		} else {
			rest = append(rest, v.Version)
		}
	}
	switch {
	case len(list) == 0:
		return "none"
	case len(rest) == 0:
		return strings.Join(active, ", ") + " in use"
	case len(active) == 0:
		return strings.Join(rest, ", ") + " installed"
	}
	return strings.Join(active, ", ") + " in use, also " + strings.Join(rest, ", ")
}
