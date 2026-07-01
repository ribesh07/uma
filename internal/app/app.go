package app

import (
	core "github.com/ribesh07/uma/internal/core"

	// "github.com/ribesh07/uma/plugins/doctor"
	"github.com/ribesh07/uma/modules/uuid"
)

func NewManager() *core.ModuleManager {

	m := core.NewModuleManager()

	m.Register(uuid.Module{})
	// m.Register(doctor.Plugin{})

	return m
}
