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
		Short: "Report what is wrong with the comments and the flows they describe",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			report, err := tool.Check(command.Context(), *configPath)
			if err != nil {
				return err
			}

			for _, problem := range report.CommentProblems {
				printFinding(command, "", archdescribe.Finding(problem))
			}

			for _, finding := range report.Errors {
				printFinding(command, "", finding)
			}

			for _, finding := range report.Warnings {
				printFinding(command, "warning: ", finding)
			}

			count := len(report.CommentProblems) + len(report.Errors)
			if count > 0 {
				return fmt.Errorf("%w: %d problems", errChecksFailed, count)
			}

			return nil
		},
	}
}

func printFinding(
	command *cobra.Command,
	prefix string,
	finding archdescribe.Finding,
) {
	command.PrintErrf(
		"%s%s: %s:%d: %s\n",
		prefix, finding.Service, finding.File, finding.Line, finding.Message,
	)
}
