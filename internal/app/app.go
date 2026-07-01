package app

import (
	"github.com/ribesh07/uma/internal/module"

	// "github.com/ribesh07/uma/plugins/doctor"
	"github.com/ribesh07/uma/plugins/uuid"
)

func NewManager() *module.Manager {

	m := module.New()

	m.Register(uuid.Plugin{})
	// m.Register(doctor.Plugin{})

	return m
}
