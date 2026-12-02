// Package archdescribe discovers what happens when each entry point of a
// repository is called and writes it in architecture formats.
package archdescribe

import (
	"errors"
	"fmt"

	"github.com/kasir-barati/archdescribe/internal/config"
	"github.com/kasir-barati/archdescribe/internal/detect"
	"github.com/kasir-barati/archdescribe/internal/emit"
	"github.com/kasir-barati/archdescribe/internal/lang"
	"github.com/kasir-barati/archdescribe/internal/model"
)

const (
	// Version is the version of the tool, not of the extracted files.
	// TODO: when the tool moves to its own repository, set it at build time
	// with -ldflags "-X github.com/kasir-barati/archdescribe.Version=..."
	// (which needs a var instead of a const) from its release version.
	Version = "0.1.0"
	// DefaultConfig is the configuration file read when none is named.
	DefaultConfig = "archdescribe.yaml"
)

var (
	errCheckNotBuilt = errors.New(
		"check is not built yet: it arrives with the comment support",
	)
	errUnknownOutput = errors.New("no output uses the format")
)

// Tool is everything the commands work with: the formats and the languages
// that were built in.
type Tool struct {
	Emitters  emit.Registry
	Parsers   lang.Registry
	Detectors detect.Registry
}

func (t Tool) load(path string) (config.Config, error) {
	formats := map[string]config.OptionsValidator{}

	for _, format := range t.Emitters.Formats() {
		emitter, _ := t.Emitters.Lookup(format)
		formats[format] = func(options map[string]any) []config.OptionError {
			_, problems := emitter.Prepare(options)

			converted := make([]config.OptionError, len(problems))
			for i, problem := range problems {
				converted[i] = config.OptionError(problem)
			}

			return converted
		}
	}

	kinds := make([]string, 0, len(model.OperationKinds()))
	for _, kind := range model.OperationKinds() {
		kinds = append(kinds, string(kind))
	}

	return config.Load(path, config.Known{
		Languages:      t.Parsers.Languages(),
		Formats:        formats,
		OperationKinds: kinds,
		Detectors:      t.Detectors.Names(),
	})
}

// Generate writes the outputs of the configuration from the extracted files.
// A non-empty format limits it to the outputs of that format.
func (t Tool) Generate(configPath, format string) error {
	cfg, err := t.load(configPath)
	if err != nil {
		return err
	}

	extracted, err := model.Read(cfg.ExtractionDir, Version)
	if err != nil {
		return err
	}

	written := 0

	for _, output := range cfg.Outputs {
		if format != "" && output.Format != format {
			continue
		}

		emitter, _ := t.Emitters.Lookup(output.Format)

		writer, _ := emitter.Prepare(output.Options)
		if err := writer.Write(extracted, output.Dir); err != nil {
			return fmt.Errorf("writing the %s output: %w", output.Format, err)
		}

		written++
	}

	if written == 0 && format != "" {
		return fmt.Errorf("%w %q", errUnknownOutput, format)
	}

	return nil
}

// Check validates the archdescribe comments and lists unresolved calls.
func (t Tool) Check(configPath string) error {
	if _, err := t.load(configPath); err != nil {
		return err
	}

	return errCheckNotBuilt
}
