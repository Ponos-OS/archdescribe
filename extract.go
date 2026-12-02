package archdescribe

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/kasir-barati/archdescribe/internal/config"
	"github.com/kasir-barati/archdescribe/internal/lang"
	"github.com/kasir-barati/archdescribe/internal/model"
	"github.com/kasir-barati/archdescribe/internal/walk"
)

var errNoParser = errors.New("no parser is registered for the language")

// SyntaxProblem is a syntax error found in a source file. The file is still
// extracted, as far as it could be read.
type SyntaxProblem struct {
	Service string
	File    string
	Line    int
	Message string
}

// Report says what Extract read.
type Report struct {
	Files        int
	SyntaxErrors []SyntaxProblem
}

// Extract reads the source of every service into the extracted files. Each
// file is written as soon as it is read, so memory does not grow with the
// number of files.
func (t Tool) Extract(ctx context.Context, configPath string) (Report, error) {
	cfg, err := t.load(configPath)
	if err != nil {
		return Report{}, err
	}

	writer, err := model.NewWriter(cfg.ExtractionDir, Version)
	if err != nil {
		return Report{}, err
	}

	var report Report

	for _, service := range cfg.Services {
		parser, ok := t.Parsers.Lookup(service.Language)
		if !ok {
			return Report{}, fmt.Errorf("%w %q", errNoParser, service.Language)
		}

		if err := extractService(
			ctx,
			writer,
			cfg,
			service,
			parser,
			&report,
		); err != nil {
			return Report{}, fmt.Errorf("extracting %s: %w", service.Name, err)
		}
	}

	if err := writer.Close(); err != nil {
		return Report{}, err
	}

	return report, nil
}

func extractService(
	ctx context.Context,
	writer *model.Writer,
	cfg config.Config,
	service config.Service,
	parser lang.Parser,
	report *Report,
) error {
	paths, err := walk.Files(walk.Options{
		Root:       service.Root,
		Base:       cfg.Dir,
		Ignore:     cfg.Ignore,
		Extensions: parser.Extensions(),
	})
	if err != nil {
		return fmt.Errorf("finding the files: %w", err)
	}

	output, err := writer.Service(emptyService(service))
	if err != nil {
		return err
	}

	err = walk.Each(
		ctx,
		paths,
		func(path string) (model.SourceFile, error) {
			return readFile(service.Root, path, parser)
		},
		func(file model.SourceFile) error {
			report.Files++

			for _, syntaxError := range file.SyntaxErrors {
				report.SyntaxErrors = append(report.SyntaxErrors, SyntaxProblem{
					Service: service.Name,
					File:    file.Path,
					Line:    syntaxError.Line,
					Message: syntaxError.Message,
				})
			}

			return output.Add(file)
		},
	)

	return errors.Join(err, output.Close())
}

func readFile(
	root, path string,
	parser lang.Parser,
) (model.SourceFile, error) {
	source, err := os.ReadFile(
		filepath.Clean(filepath.Join(root, filepath.FromSlash(path))),
	)
	if err != nil {
		return model.SourceFile{}, fmt.Errorf("reading %s: %w", path, err)
	}

	return parser.Parse(path, source)
}

func emptyService(service config.Service) model.Service {
	return model.Service{
		Name:        service.Name,
		Language:    service.Language,
		EntryPoints: []model.EntryPoint{},
		Operations:  []model.Operation{},
		Unresolved:  []model.Unresolved{},
		Comments:    []model.Comment{},
	}
}
