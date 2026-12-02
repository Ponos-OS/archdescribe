package main

import (
	"fmt"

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
		RunE: func(command *cobra.Command, _ []string) error {
			report, err := tool.Extract(command.Context(), *configPath)
			if err != nil {
				return err
			}

			for _, problem := range report.SyntaxErrors {
				command.PrintErrf(
					"%s: %s:%d: %s\n",
					problem.Service,
					problem.File,
					problem.Line,
					problem.Message,
				)
			}

			for _, problem := range report.CommentProblems {
				command.PrintErrf(
					"%s: %s:%d: %s\n",
					problem.Service,
					problem.File,
					problem.Line,
					problem.Message,
				)
			}

			_, err = fmt.Fprintf(
				command.OutOrStdout(),
				"read %d files, %d syntax errors, found %d entry points and %d operations\n",
				report.Files,
				len(report.SyntaxErrors),
				report.EntryPoints,
				report.Operations,
			)
			if err != nil {
				return fmt.Errorf("writing the summary: %w", err)
			}

			return nil
		},
	}
}
