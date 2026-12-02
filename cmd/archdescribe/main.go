package main

import (
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/kasir-barati/archdescribe"
	"github.com/kasir-barati/archdescribe/internal/emit"
	"github.com/kasir-barati/archdescribe/internal/emit/c4"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func newTool() archdescribe.Tool {
	return archdescribe.Tool{
		Emitters:  emit.NewRegistry(c4.Emitter{}),
		Languages: []string{"python"},
	}
}

func run(args []string, stdout io.Writer) error {
	root := newRootCommand(newTool())
	root.SetArgs(args)
	root.SetOut(stdout)

	return root.Execute()
}

func newRootCommand(tool archdescribe.Tool) *cobra.Command {
	root := &cobra.Command{
		Use:           "archdescribe",
		Short:         "Describe the architecture flows found in the code",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.CompletionOptions.DisableDefaultCmd = true

	configPath := root.PersistentFlags().String(
		"config",
		archdescribe.DefaultConfig,
		"path of the configuration file",
	)

	root.AddCommand(
		newExtractCommand(tool, configPath),
		newGenerateCommand(tool, configPath),
		newCheckCommand(tool, configPath),
		newVersionCommand(tool),
	)

	return root
}
