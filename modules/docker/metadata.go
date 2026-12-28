package docker

import "github.com/ribesh07/uma/internal/core"

func (Module) Metadata() core.Metadata {
	return core.Metadata{
		Name:        "docker",
		Description: "Manage containers from one menu",
		Version:     "1.0.0",
		Category:    "Docker",
	}
}
