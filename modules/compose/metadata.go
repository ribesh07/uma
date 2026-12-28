package compose

import "github.com/ribesh07/uma/internal/core"

func (Module) Metadata() core.Metadata {
	return core.Metadata{
		Name:        "compose",
		Description: "Manage Docker Compose projects",
		Version:     "1.0.0",
		Category:    "Docker",
	}
}
