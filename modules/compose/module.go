package compose

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/ribesh07/uma/internal/docker"
	"github.com/ribesh07/uma/internal/system"
	"github.com/ribesh07/uma/internal/ui"
	dockermenu "github.com/ribesh07/uma/modules/docker"
	"github.com/spf13/cobra"
)

type Module struct{}

func (Module) Command() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "compose",
		Short: "Compose project menu: start, stop, update, logs",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := connect(cmd.Context())
			if err != nil {
				return err
			}
			if !ui.Interactive() {
				return printProjects(cmd.Context(), client)
			}
			return showMenus(client)
		},
	}

	var follow, yes bool
	logs := action("logs", "Show the logs of all its containers", func(ctx context.Context, c *docker.Client, p docker.Project) error {
		run := c.ComposeLogs(ctx, p, follow)
		run.Stdout, run.Stderr = os.Stdout, os.Stderr
		return run.Run()
	})
	logs.Flags().BoolVarP(&follow, "follow", "f", false, "keep showing new lines")
	down := action("down", "Remove its containers, volumes are kept", func(ctx context.Context, c *docker.Client, p docker.Project) error {
		if !yes && !ui.Confirm("Remove the containers of "+p.Name+"? Volumes are kept.") {
			return errors.New("nothing was removed, use --yes to skip the question")
		}
		return c.Stream(ctx, os.Stderr, p.Args("down")...)
	})
	down.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask")

	cmd.AddCommand(
		&cobra.Command{
			Use:   "new",
			Short: "Write or paste a new compose file, check it and start it",
			Args:  cobra.NoArgs,
			RunE: func(cmd *cobra.Command, args []string) error {
				client, err := connect(cmd.Context())
				if err != nil {
					return err
				}
				return write(cmd.Context(), client, "")
			},
		},
		action("edit", "Edit a compose file made with uma compose new", func(ctx context.Context, c *docker.Client, p docker.Project) error {
			if !p.Saved {
				return errors.New(p.Name + " was not made in uma, its file is " + strings.Join(p.Files, ", "))
			}
			return write(ctx, c, p.Name)
		}),
		&cobra.Command{
			Use:   "ls",
			Short: "List projects",
			Args:  cobra.NoArgs,
			RunE: func(cmd *cobra.Command, args []string) error {
				client, err := connect(cmd.Context())
				if err != nil {
					return err
				}
				return printProjects(cmd.Context(), client)
			},
		},
		action("up", "Create or update it from its compose file", up),
		action("start", "Start its containers", simple("start")),
		action("stop", "Stop its containers", simple("stop")),
		action("restart", "Restart its containers", simple("restart")),
		logs, down,
	)
	return cmd
}

func connect(ctx context.Context) (*docker.Client, error) {
	client, err := docker.Connect(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := client.ComposeVersion(ctx); err != nil {
		return nil, errors.New("docker compose is not installed, run: uma install")
	}
	return client, nil
}

// showMenus goes back and forth between projects and their containers
func showMenus(client *docker.Client) error {
	selected := ""
	for {
		project, err := pickProject(client, selected)
		if err != nil || project == "" {
			return err
		}
		if err := dockermenu.ShowMenu(client, project); err != nil {
			return err
		}
		selected = project
	}
}

// action builds a subcommand, without a name it uses the project in this folder
func action(name, short string, do func(context.Context, *docker.Client, docker.Project) error) *cobra.Command {
	return &cobra.Command{
		Use:   name + " [project]",
		Short: short,
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := connect(cmd.Context())
			if err != nil {
				return err
			}
			project, err := find(cmd.Context(), client, args)
			if err != nil {
				return err
			}
			return do(cmd.Context(), client, project)
		},
	}
}

func find(ctx context.Context, client *docker.Client, args []string) (docker.Project, error) {
	dir, err := os.Getwd()
	if err != nil {
		return docker.Project{}, err
	}
	savedDir, err := system.ComposeDir()
	if err != nil {
		return docker.Project{}, err
	}
	projects, err := client.Projects(ctx, dir, savedDir)
	if err != nil && len(args) == 0 {
		return docker.Project{}, err
	}
	var names []string
	for _, p := range projects {
		if len(args) == 1 && p.Name == args[0] || len(args) == 0 && p.Dir() == dir {
			return p, nil
		}
		names = append(names, p.Name)
	}
	if len(args) == 0 {
		return docker.Project{}, errors.New("no compose project in this folder, name one of: " + strings.Join(names, ", "))
	}
	return docker.Project{}, fmt.Errorf("unknown project %q, choose from: %s", args[0], strings.Join(names, ", "))
}

func up(ctx context.Context, c *docker.Client, p docker.Project) error {
	args, err := p.UpArgs()
	if err != nil {
		return err
	}
	if p.Saved {
		if err := c.CheckFile(ctx, p).Problem(); err != nil {
			return fmt.Errorf("%w\nfix it with: uma compose edit %s", err, p.Name)
		}
	}
	return c.Stream(ctx, os.Stderr, args...)
}

// write opens the editor outside the menu, an empty name makes a new project
func write(ctx context.Context, c *docker.Client, name string) error {
	if !ui.Interactive() {
		return errors.New("this needs a terminal for the editor")
	}
	savedDir, err := system.ComposeDir()
	if err != nil {
		return err
	}
	w := &writer{client: c, savedDir: savedDir, name: name}
	if err := w.Run(); err != nil {
		return err
	}
	if w.start {
		return up(ctx, c, docker.SavedProject(savedDir, w.name))
	}
	fmt.Println(w.message)
	return nil
}

func simple(command string) func(context.Context, *docker.Client, docker.Project) error {
	return func(ctx context.Context, c *docker.Client, p docker.Project) error {
		if p.New {
			return errors.New(p.Name + " has no containers yet, create them with: uma compose up")
		}
		return c.Stream(ctx, os.Stderr, p.Args(command)...)
	}
}

func printProjects(ctx context.Context, client *docker.Client) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	savedDir, err := system.ComposeDir()
	if err != nil {
		return err
	}
	projects, err := client.Projects(ctx, dir, savedDir)
	for _, p := range projects {
		fmt.Printf("%s %s %s\n", ui.Cell(p.Name, 24), ui.Cell(p.Status, 20), p.Dir())
	}
	return err
}
