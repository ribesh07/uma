package core

import "github.com/spf13/cobra"

type ModuleManager struct {
	modules []Module
}

func NewModuleManager() *ModuleManager {
	return &ModuleManager{
		modules: make([]Module, 0),
	}
}

func (m *ModuleManager) Register(mod Module) {
	m.modules = append(m.modules, mod)
}

func (m *ModuleManager) Load(root *cobra.Command) {
	for _, mod := range m.modules {
		root.AddCommand(mod.Command())
	}
}
