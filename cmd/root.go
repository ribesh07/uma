package cmd

import (
	"os"

	"github.com/ribesh07/uma/internal/app"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "uma",
	Short: "Uma Developer Toolkit",
	// a failed install should show the error, not the help text
	SilenceUsage: true,
	Long: `Uma is an open-source developer toolkit.

It provides utilities for developers,
DevOps engineers, and backend engineers.

Features include:
- Docker
- PostgreSQL
- JWT
- JSON
- UUID
- Networking
- File utilities
- System diagnostics
- and much more.`,
}

func Execute() {

	manager := app.NewManager()
	manager.Load(rootCmd)

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
