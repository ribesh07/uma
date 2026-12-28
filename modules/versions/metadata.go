package versions

import "github.com/ribesh07/uma/internal/core"

func (Module) Metadata() core.Metadata {
	return core.Metadata{
		Name:        "versions",
		Description: "Switch language versions",
		Version:     "1.0.0",
		Category:    "Setup",
	}
}
