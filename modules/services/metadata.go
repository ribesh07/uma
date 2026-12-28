package services

import "github.com/ribesh07/uma/internal/core"

func (Module) Metadata() core.Metadata {
	return core.Metadata{
		Name:        "services",
		Description: "Run databases and developer services in Docker",
		Version:     "1.0.0",
		Category:    "Services",
	}
}
