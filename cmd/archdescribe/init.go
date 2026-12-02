package main

import (
	"github.com/spf13/cobra"

	"github.com/kasir-barati/archdescribe"
)

func newInitCommand(configPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "init",
		Short: "Write a starter configuration file",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			if err := archdescribe.Init(*configPath); err != nil {
				return err
			}

			command.Printf("wrote %s\n", *configPath)

			return nil
		},
	}
}
