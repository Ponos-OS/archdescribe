package main

import (
	"github.com/spf13/cobra"

	"github.com/kasir-barati/archdescribe"
)

func newCheckCommand(
	tool archdescribe.Tool,
	configPath *string,
) *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "Validate the archdescribe comments and list unresolved calls",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			return tool.Check(*configPath)
		},
	}
}
