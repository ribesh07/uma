package uuid

import (
	"github.com/google/uuid"
	"github.com/spf13/cobra"
)

type Plugin struct{}

func (Plugin) Name() string {
	return "uuid"
}

func (Plugin) Command() *cobra.Command {

	return &cobra.Command{
		Use:   "uuid",
		Short: "Generate UUID",
		Run: func(cmd *cobra.Command, args []string) {
			cmd.Println(uuid.New())
		},
	}

}
