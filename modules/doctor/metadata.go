package doctor

import "github.com/ribesh07/uma/internal/core"

func (Module) Metadata() core.Metadata {
	return core.Metadata{
		Name:        "doctor",
		Description: "Check this machine for problems",
		Version:     "1.0.0",
		Category:    "Setup",
	}
}
