package main

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/kasir-barati/archdescribe"
)

var errChecksFailed = errors.New("the check failed")

func newCheckCommand(
	tool archdescribe.Tool,
	configPath *string,
) *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "Report what is wrong with the archdescribe comments",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			report, err := tool.Check(command.Context(), *configPath)
			if err != nil {
				return err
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

			if count := len(report.CommentProblems); count > 0 {
				return fmt.Errorf("%w: %d problems", errChecksFailed, count)
			}

			return nil
		},
	}
}
