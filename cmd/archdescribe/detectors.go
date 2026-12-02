package main

import (
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/kasir-barati/archdescribe"
)

// columnPadding is the space between the columns of the list.
const columnPadding = 2

func newDetectorsCommand(
	tool archdescribe.Tool,
	configPath *string,
) *cobra.Command {
	return &cobra.Command{
		Use:   "detectors",
		Short: "List the detectors in effect and where each comes from",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			infos, err := tool.ListDetectors(*configPath)
			if err != nil {
				return err
			}

			table := tabwriter.NewWriter(
				command.OutOrStdout(), 0, 0, columnPadding, ' ', 0,
			)

			for _, info := range infos {
				state := "in effect"
				if info.Disabled {
					state = "disabled"
				}

				_, err = fmt.Fprintf(
					table,
					"%s\t%s\t%s\t%s\t%s\n",
					info.Name, info.Origin, info.Language, state, info.Detail,
				)
				if err != nil {
					return fmt.Errorf("writing the detectors: %w", err)
				}
			}

			if err = table.Flush(); err != nil {
				return fmt.Errorf("writing the detectors: %w", err)
			}

			return nil
		},
	}
}
