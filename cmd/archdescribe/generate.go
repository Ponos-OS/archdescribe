package main

import (
	"github.com/spf13/cobra"

	"github.com/kasir-barati/archdescribe"
)

func newGenerateCommand(
	tool archdescribe.Tool,
	configPath *string,
) *cobra.Command {
	var format string

	command := &cobra.Command{
		Use:   "generate",
		Short: "Write every configured output from the extracted files",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			return tool.Generate(*configPath, format)
		},
	}
	command.Flags().StringVar(
		&format,
		"format",
		"",
		"write only the outputs of this format",
	)

	return command
}
