package main

import (
	"github.com/spf13/cobra"

	"github.com/kasir-barati/archdescribe"
)

func newExtractCommand(
	tool archdescribe.Tool,
	configPath *string,
) *cobra.Command {
	return &cobra.Command{
		Use:   "extract",
		Short: "Write the extracted files from the source of every service",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			return tool.Extract(*configPath)
		},
	}
}
