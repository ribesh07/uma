package uuid

import "github.com/ribesh07/uma/internal/core"

func (Module) Metadata() core.Metadata {
	return core.Metadata{
		Name:        "uuid",
		Description: "Generate UUID version 4",
		Version:     "1.0.0",
		Category:    "Utilities",
	}
}
