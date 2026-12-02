package main

import (
	"github.com/spf13/cobra"

	"github.com/kasir-barati/archdescribe"
)

func newExplainCommand(
	tool archdescribe.Tool,
	configPath *string,
) *cobra.Command {
	return &cobra.Command{
		Use:   "explain <entry point>",
		Short: "Print the flow of an entry point, such as \"POST /orders\"",
		Args:  cobra.ExactArgs(1),
		RunE: func(command *cobra.Command, args []string) error {
			return tool.Explain(*configPath, args[0], command.OutOrStdout())
		},
	}
}
