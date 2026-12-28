package dbx

import (
	"github.com/ribesh07/uma/external"
	"github.com/ribesh07/uma/modules/services"
	"github.com/spf13/cobra"
)

type Module struct{}

// Command starts DBX and opens its panel, it is one service of uma services
func (Module) Command() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "dbx",
		Short: "Start DBX to browse databases, and show its link",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			service, _ := external.Find("dbx")
			return services.Run(cmd.Context(), "uma dbx", []external.Service{service}, true)
		},
	}
	cmd.AddCommand(services.Actions("dbx")...)
	return cmd
}
