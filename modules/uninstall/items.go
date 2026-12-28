package uninstall

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/ribesh07/uma/external"
	"github.com/ribesh07/uma/internal/catalog"
	"github.com/ribesh07/uma/internal/docker"
	"github.com/ribesh07/uma/internal/system"
	"github.com/ribesh07/uma/internal/ui"
	"github.com/ribesh07/uma/internal/versions"
)

// managerID is the name of the version manager in the list
const managerID = "versions"

// item is one thing uma installed. Exactly one of the kinds is set.
type item struct {
	id        string
	name      string
	packages  []string          // system packages
	service   *external.Service // Docker service
	container bool              // the service has a container
	hasData   bool              // the service has a data volume
	manager   bool              // mise and its versions

	selected   bool
	deleteData bool
}

// where tells the kind of the item
func (it item) where() string {
	switch {
	case it.service != nil:
		return "docker"
	case it.manager:
		return "home"
	}
	return "system"
}

// effect says in plain words what will happen
func (it item) effect() string {
	switch {
	case it.manager:
		return "delete mise and every language version it installed"
	case it.service == nil:
		return "remove " + strings.Join(it.packages, ", ")
	case it.deleteData && it.container:
		return "remove the container and DELETE ALL ITS DATA"
	case it.deleteData:
		return "DELETE ALL ITS DATA"
	case it.hasData:
		return "remove the container, keep the data"
	}
	return "remove the container"
}

// env is what the removal steps need
type env struct {
	dir     string
	pm      system.PackageManager
	manager *external.Manager // nil when Docker cannot be used
}

func newEnv(ctx context.Context) (env, error) {
	dir, err := system.StateDir()
	if err != nil {
		return env{}, err
	}
	// both may be missing, then their items are just not listed
	pm, _ := system.DetectPackageManager()
	e := env{dir: dir, pm: pm}
	client, err := docker.Connect(ctx)
	if err == nil {
		e.manager = &external.Manager{Docker: client}
	} else if !errors.Is(err, docker.ErrNotInstalled) {
		fmt.Fprintln(os.Stderr, "Docker services are not listed:", ui.OneLine(err.Error()))
	}
	return e, nil
}

// find lists only things that uma itself installed
func (e env) find(ctx context.Context) ([]item, error) {
	var items []item
	for _, tool := range append(slices.Clone(catalog.All), catalog.Compose, catalog.NodeLibraries) {
		if packages := catalog.Recorded(e.pm, e.dir, tool.ID); len(packages) > 0 {
			items = append(items, item{id: tool.ID, name: tool.Name, packages: packages})
		}
	}
	if versions.InstalledByUma(e.dir) {
		items = append(items, item{id: managerID, name: "Version manager", manager: true})
	}
	if e.manager == nil {
		return items, nil
	}
	for _, s := range external.All {
		status, err := e.manager.Status(ctx, s)
		if err != nil {
			// a container with this name that uma did not make
			continue
		}
		hasData, err := e.manager.HasData(ctx, s)
		if err != nil {
			return nil, err
		}
		if status.Exists || hasData {
			items = append(items, item{id: s.ID, name: s.Name, service: &s, container: status.Exists, hasData: hasData})
		}
	}
	return items, nil
}

// choose selects items by name, for use without the menu
func choose(items []item, names []string, onSystem, data bool) ([]item, error) {
	var out []item
	for _, name := range names {
		i := slices.IndexFunc(items, func(it item) bool {
			// a database can be on the system and in Docker
			return it.id == name && (it.service == nil || !onSystem)
		})
		if !onSystem {
			if j := slices.IndexFunc(items, func(it item) bool { return it.id == name && it.service != nil }); j >= 0 {
				i = j
			}
		}
		if i < 0 {
			return nil, fmt.Errorf("uma did not install %s, so it will not remove it", name)
		}
		it := items[i]
		it.deleteData = data && it.hasData
		if !it.container && it.service != nil && !it.deleteData {
			return nil, fmt.Errorf("only the data of %s is left, add --data to delete it", it.name)
		}
		out = append(out, it)
	}
	return out, nil
}
