package docker

import (
	"context"
	"errors"
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/ribesh07/uma/internal/docker"
	"github.com/ribesh07/uma/internal/ui"
	"github.com/spf13/cobra"
)

type Module struct{}

func (Module) Command() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "docker",
		Short: "Container menu, and build, push and login for images",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := docker.Connect(cmd.Context())
			if err != nil {
				return err
			}
			// without a terminal, print the list
			if !ui.Interactive() {
				return printList(cmd.Context(), client)
			}
			return ShowMenu(client, "")
		},
	}

	cmd.AddCommand(&cobra.Command{
		Use:   "ps",
		Short: "List containers",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := docker.Connect(cmd.Context())
			if err != nil {
				return err
			}
			return printList(cmd.Context(), client)
		},
	})
	cmd.AddCommand(
		action("start", "Start a container", (*docker.Client).Start),
		action("stop", "Stop a container", (*docker.Client).Stop),
		action("restart", "Restart a container", (*docker.Client).Restart),
		logsCommand(),
		action("shell", "Open a shell in a container", openShell),
		buildCommand(), pushCommand(), loginCommand(),
	)
	return cmd
}

// ShowMenu opens the container menu, for one compose project or for all
func ShowMenu(client *docker.Client, project string) error {
	_, err := tea.NewProgram(newMenu(client, project)).Run()
	return err
}

// action builds a subcommand that takes one container name
func action(name, short string, do func(*docker.Client, context.Context, string) error) *cobra.Command {
	return &cobra.Command{
		Use:               name + " <container>",
		Short:             short,
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeNames,
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := docker.Connect(cmd.Context())
			if err != nil {
				return err
			}
			return do(client, cmd.Context(), args[0])
		},
	}
}

func logsCommand() *cobra.Command {
	var follow bool
	cmd := action("logs", "Show container logs", func(c *docker.Client, ctx context.Context, name string) error {
		run := c.Logs(ctx, name, follow)
		run.Stdout, run.Stderr = os.Stdout, os.Stderr
		return run.Run()
	})
	cmd.Flags().BoolVarP(&follow, "follow", "f", false, "keep showing new lines")
	return cmd
}

func openShell(c *docker.Client, ctx context.Context, name string) error {
	if !ui.Interactive() {
		return errors.New("a shell needs a terminal")
	}
	run := c.Shell(ctx, name)
	run.Stdin, run.Stdout, run.Stderr = os.Stdin, os.Stdout, os.Stderr
	return run.Run()
}

// completeNames gives container names to shell completion
func completeNames(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	client, err := docker.Connect(cmd.Context())
	if err != nil {
		return nil, cobra.ShellCompDirectiveError
	}
	list, err := client.List(cmd.Context(), "")
	if err != nil {
		return nil, cobra.ShellCompDirectiveError
	}
	var names []string
	for _, c := range list {
		names = append(names, c.Name)
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}

func printList(ctx context.Context, client *docker.Client) error {
	list, err := client.List(ctx, "")
	if err != nil {
		return err
	}
	for _, c := range list {
		fmt.Printf("%s %s %s\n", ui.Cell(c.Name, 32), ui.Cell(c.Status, 28), c.Image)
	}
	return nil
}
