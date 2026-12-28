package app

import (
	core "github.com/ribesh07/uma/internal/core"

	"github.com/ribesh07/uma/modules/dbx"
	"github.com/ribesh07/uma/modules/docker"
	"github.com/ribesh07/uma/modules/services"
	"github.com/ribesh07/uma/modules/setup"
	"github.com/ribesh07/uma/modules/uuid"
)

func NewManager() *core.ModuleManager {

	m := core.NewModuleManager()

	// add new modules here
	m.Register(setup.Module{})
	m.Register(docker.Module{})
	m.Register(services.Module{})
	m.Register(dbx.Module{})
	m.Register(uuid.Module{})

	return m
}
