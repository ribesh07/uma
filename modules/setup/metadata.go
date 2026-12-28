package setup

import "github.com/ribesh07/uma/internal/core"

func (Module) Metadata() core.Metadata {
	return core.Metadata{
		Name:        "init",
		Description: "Install languages, tools and databases",
		Version:     "1.0.0",
		Category:    "Setup",
	}
}
