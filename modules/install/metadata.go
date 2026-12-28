package install

import "github.com/ribesh07/uma/internal/core"

func (Module) Metadata() core.Metadata {
	return core.Metadata{
		Name:        "install",
		Description: "Install everything uma needs",
		Version:     "1.0.0",
		Category:    "Setup",
	}
}
