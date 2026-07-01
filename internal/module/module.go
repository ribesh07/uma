package module

import "github.com/spf13/cobra"

type Module interface {
	Name() string
	Command() *cobra.Command
}
