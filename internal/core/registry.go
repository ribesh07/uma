package core

type Registry struct {
	modules []Module
}

func NewRegistry() *Registry {
	return &Registry{
		modules: make([]Module, 0),
	}
}

func (r *Registry) Register(m Module) {
	r.modules = append(r.modules, m)
}

func (r *Registry) Modules() []Module {
	return r.modules
}
