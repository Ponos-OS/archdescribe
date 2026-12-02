package archdescribe

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/kasir-barati/archdescribe/internal/config"
	"github.com/kasir-barati/archdescribe/internal/detect"
	"github.com/kasir-barati/archdescribe/internal/lang"
	"github.com/kasir-barati/archdescribe/internal/model"
	"github.com/kasir-barati/archdescribe/internal/resolve"
	"github.com/kasir-barati/archdescribe/internal/walk"
)

var (
	errNoParser      = errors.New("no parser is registered for the language")
	errNoConventions = errors.New(
		"the parser of the language has no resolve conventions",
	)
)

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
	EntryPoints  int
	SyntaxErrors []SyntaxProblem
}

// Extract reads the source of every service, finds its entry points and
// writes the extracted files. The facts of one service are held in memory
// until detection is done, so memory grows with the largest service.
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

		if err := t.extractService(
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

func (t Tool) extractService(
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

	files := make([]model.SourceFile, 0, len(paths))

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

			files = append(files, file)

			return nil
		},
	)
	if err != nil {
		return err
	}

	found, err := t.detect(cfg, service, parser, files)
	if err != nil {
		return err
	}

	report.EntryPoints += len(found.EntryPoints)

	return writeService(writer, service, found, files)
}

// detect finds what the detectors of the service's language recognize. The
// facts of the whole service are needed at once, so unlike reading, this
// step holds them all in memory.
func (t Tool) detect(
	cfg config.Config,
	service config.Service,
	parser lang.Parser,
	files []model.SourceFile,
) (detect.Result, error) {
	conventions, ok := parser.(resolve.Conventions)
	if !ok {
		return detect.Result{}, fmt.Errorf(
			"%w %q", errNoConventions, service.Language,
		)
	}

	input := detect.Input{
		Service:  service.Name,
		Files:    files,
		Resolver: resolve.New(files, cfg.ResolveDepth, conventions),
	}

	var found detect.Result

	for _, detector := range t.Detectors.For(
		service.Language,
		cfg.Detectors.Disable,
	) {
		found.Add(detector.EntryPoints(input))
	}

	return found, nil
}

func writeService(
	writer *model.Writer,
	service config.Service,
	found detect.Result,
	files []model.SourceFile,
) error {
	head := emptyService(service)
	head.EntryPoints = append(head.EntryPoints, found.EntryPoints...)
	head.Unresolved = append(head.Unresolved, found.Unresolved...)

	output, err := writer.Service(head)
	if err != nil {
		return err
	}

	for _, file := range files {
		if err = output.Add(file); err != nil {
			break
		}
	}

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
