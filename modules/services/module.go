package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/ribesh07/uma/external"
	"github.com/ribesh07/uma/internal/docker"
	"github.com/ribesh07/uma/internal/system"
	"github.com/ribesh07/uma/internal/ui"
	"github.com/spf13/cobra"
)

type Module struct{}

func (Module) Command() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "services",
		Short: "Start and stop databases, DBX and other services",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return Run(cmd.Context(), "uma services", external.All, false)
		},
	}
	cmd.AddCommand(Actions("")...)
	return cmd
}

// Run opens the panel, or prints the state when there is no terminal
func Run(ctx context.Context, title string, list []external.Service, autoStart bool) error {
	manager, err := connect(ctx)
	if err != nil {
		return err
	}
	if ui.Interactive() {
		return showPanel(title, manager, list, autoStart)
	}
	for _, s := range list {
		if autoStart {
			if err := start(ctx, manager, s); err != nil {
				return err
			}
			continue
		}
		if err := printStatus(ctx, manager, s); err != nil {
			return err
		}
	}
	return nil
}

func connect(ctx context.Context) (*external.Manager, error) {
	client, err := docker.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return &external.Manager{Docker: client}, nil
}

// Actions builds start, stop, status, open and logs.
// With a fixed id the commands take no name, like uma dbx start.
func Actions(fixed string) []*cobra.Command {
	build := func(name, short string, do func(context.Context, *external.Manager, external.Service) error) *cobra.Command {
		cmd := &cobra.Command{Use: name, Short: short, Args: cobra.NoArgs}
		if fixed == "" {
			cmd.Use += " <service>"
			cmd.Args = cobra.ExactArgs(1)
			cmd.ValidArgs = strings.Split(serviceIDs(), ", ")
		}
		cmd.RunE = func(cmd *cobra.Command, args []string) error {
			id := fixed
			if id == "" {
				id = args[0]
			}
			service, ok := external.Find(id)
			if !ok {
				return fmt.Errorf("unknown service %q, choose from: %s", id, serviceIDs())
			}
			manager, err := connect(cmd.Context())
			if err != nil {
				return err
			}
			return do(cmd.Context(), manager, service)
		}
		return cmd
	}
	var data, yes bool
	remove := build("remove", "Delete it, its data is kept unless you add --data", func(ctx context.Context, m *external.Manager, s external.Service) error {
		return remove(ctx, m, s, data, yes)
	})
	remove.Flags().BoolVar(&data, "data", false, "also delete its data, this cannot be undone")
	remove.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask")

	return []*cobra.Command{
		remove,
		build("start", "Start it and show its address", start),
		build("stop", "Stop it and keep its data", func(ctx context.Context, m *external.Manager, s external.Service) error {
			if err := m.Stop(ctx, s); err != nil {
				return err
			}
			fmt.Println(s.Name, "stopped")
			return nil
		}),
		build("status", "Show if it is running", printStatus),
		build("open", "Start it and open it in the browser", open),
		build("logs", "Show its last logs", func(ctx context.Context, m *external.Manager, s external.Service) error {
			run := m.Docker.Logs(ctx, s.ContainerName(), false)
			run.Stdout, run.Stderr = os.Stdout, os.Stderr
			return run.Run()
		}),
	}
}

func serviceIDs() string {
	var ids []string
	for _, s := range external.All {
		ids = append(ids, s.ID)
	}
	return strings.Join(ids, ", ")
}

// start runs a service, waits for its page and prints the address
func start(ctx context.Context, m *external.Manager, s external.Service) error {
	if err := m.Start(ctx, s, os.Stderr); err != nil {
		return err
	}
	status, err := m.Status(ctx, s)
	if err != nil {
		return err
	}
	if s.Web && status.Address() != "" {
		if err := m.WaitWeb(ctx, status.Address()); err != nil {
			return err
		}
	}
	return printStatus(ctx, m, s)
}

func open(ctx context.Context, m *external.Manager, s external.Service) error {
	if !s.Web {
		return fmt.Errorf("%s has no web page, open it with: uma dbx", s.Name)
	}
	if err := start(ctx, m, s); err != nil {
		return err
	}
	status, err := m.Status(ctx, s)
	if err != nil {
		return err
	}
	return system.OpenURL(status.Address())
}

// remove deletes the container, and the data only with --data
func remove(ctx context.Context, m *external.Manager, s external.Service, data, yes bool) error {
	status, err := m.Status(ctx, s)
	if err != nil {
		return err
	}
	hasData, err := m.HasData(ctx, s)
	if err != nil {
		return err
	}
	switch {
	case !status.Exists && !hasData:
		return fmt.Errorf("%s is not here, nothing to remove", s.Name)
	case !status.Exists && !data:
		return fmt.Errorf("only the data of %s is left, add --data to delete it", s.Name)
	}

	if !yes {
		agreed := false
		if data && hasData {
			agreed = ui.ConfirmWord("This deletes "+s.Name+" and ALL ITS DATA forever.", "delete")
		} else {
			agreed = ui.Confirm("Remove " + s.Name + "? Its data is kept.")
		}
		if !agreed {
			return errors.New("nothing was removed, use --yes to skip the question")
		}
	}
	if err := m.Remove(ctx, s, data); err != nil {
		return err
	}
	switch {
	case data:
		fmt.Println(s.Name, "and its data are deleted")
	case hasData:
		fmt.Println(s.Name, "removed, its data is kept")
	default:
		fmt.Println(s.Name, "removed")
	}
	return nil
}

func printStatus(ctx context.Context, m *external.Manager, s external.Service) error {
	status, err := m.Status(ctx, s)
	if err != nil {
		return err
	}
	text := "stopped"
	if status.Running {
		text = "running  " + status.Address()
	}
	fmt.Printf("%s %s\n", ui.Cell(s.Name, 14), text)
	return nil
}
