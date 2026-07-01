package core

import "github.com/spf13/cobra"

type Metadata struct {
	Name        string
	Description string
	Version     string
	Category    string
}

type Module interface {
	Metadata() Metadata
	Command() *cobra.Command
}
