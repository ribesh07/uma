package module

import "github.com/spf13/cobra"

type Manager struct {
	modules []Module
}

func New() *Manager {
	return &Manager{
		modules: make([]Module, 0),
	}
}

func (m *Manager) Register(mod Module) {
	m.modules = append(m.modules, mod)
}

func (m *Manager) Load(root *cobra.Command) {
	for _, mod := range m.modules {
		root.AddCommand(mod.Command())
	}
}
