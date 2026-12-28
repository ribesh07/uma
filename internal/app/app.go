package app

import (
	core "github.com/ribesh07/uma/internal/core"

	"github.com/ribesh07/uma/modules/compose"
	"github.com/ribesh07/uma/modules/dbx"
	"github.com/ribesh07/uma/modules/docker"
	"github.com/ribesh07/uma/modules/doctor"
	"github.com/ribesh07/uma/modules/install"
	"github.com/ribesh07/uma/modules/services"
	"github.com/ribesh07/uma/modules/setup"
	"github.com/ribesh07/uma/modules/uninstall"
	"github.com/ribesh07/uma/modules/uuid"
	"github.com/ribesh07/uma/modules/versions"
)

func NewManager() *core.ModuleManager {

	m := core.NewModuleManager()

	// add new modules here
	m.Register(install.Module{})
	m.Register(setup.Module{})
	m.Register(uninstall.Module{})
	m.Register(doctor.Module{})
	m.Register(versions.Module{})
	m.Register(docker.Module{})
	m.Register(compose.Module{})
	m.Register(services.Module{})
	m.Register(dbx.Module{})
	m.Register(uuid.Module{})

	return m
}
