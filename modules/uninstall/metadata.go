package uninstall

import "github.com/ribesh07/uma/internal/core"

func (Module) Metadata() core.Metadata {
	return core.Metadata{
		Name:        "uninstall",
		Description: "Remove what uma installed",
		Version:     "1.0.0",
		Category:    "Setup",
	}
}
