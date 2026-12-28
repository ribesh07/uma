package dbx

import "github.com/ribesh07/uma/internal/core"

func (Module) Metadata() core.Metadata {
	return core.Metadata{
		Name:        "dbx",
		Description: "Browse databases with DBX",
		Version:     "1.0.0",
		Category:    "Services",
	}
}
