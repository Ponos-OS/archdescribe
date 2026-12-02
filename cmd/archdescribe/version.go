package main

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kasir-barati/archdescribe"
)

func newVersionCommand(tool archdescribe.Tool) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the tool and extracted-files versions and the formats",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			_, err := fmt.Fprintf(
				command.OutOrStdout(),
				"archdescribe %s\nformats: %s\n",
				archdescribe.Version,
				strings.Join(tool.Emitters.Formats(), ", "),
			)
			if err != nil {
				return fmt.Errorf("writing the version: %w", err)
			}

			return nil
		},
	}
}
