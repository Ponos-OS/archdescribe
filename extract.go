package archdescribe

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/kasir-barati/archdescribe/internal/check"
	"github.com/kasir-barati/archdescribe/internal/comments"
	"github.com/kasir-barati/archdescribe/internal/config"
	"github.com/kasir-barati/archdescribe/internal/flow"
	"github.com/kasir-barati/archdescribe/internal/lang"
	"github.com/kasir-barati/archdescribe/internal/model"
	"github.com/kasir-barati/archdescribe/internal/resolve"
	"github.com/kasir-barati/archdescribe/internal/walk"
)

var (
	errNoParser      = errors.New("no parser is registered for the language")
	errNoConventions = errors.New("the language cannot resolve calls")
)

// language is a parser that also tells the resolver what its names mean.
type language interface {
	lang.Parser
	resolve.Conventions
}

// SyntaxProblem is a syntax error found in a source file. The file is still
// extracted, as far as it could be read.
type SyntaxProblem struct {
	Service string
	File    string
	Line    int
	Message string
}

// CommentProblem is something wrong with an archdescribe comment.
type CommentProblem struct {
	Service string
	File    string
	Line    int
	Message string
}

// Finding is something Check found, at a place in the source of a service.
type Finding = check.Finding

// Report says what Extract and Check read, and what Check found.
type Report struct {
	Files           int
	EntryPoints     int
	Operations      int
	SyntaxErrors    []SyntaxProblem
	CommentProblems []CommentProblem
	// Errors and Warnings are what Check found in the flows; Errors fail it.
	Errors   []Finding
	Warnings []Finding
}

// analysis is what is known about one service once its files are read.
type analysis struct {
	files       []model.SourceFile
	entryPoints []model.EntryPoint
	operations  []model.Operation
	comments    []model.Comment
	flows       []model.Flow
}

// Extract reads the source of every service and writes the extracted files:
// the facts of each file, and the entry points and operations its comments
// declare.
func (t Tool) Extract(ctx context.Context, configPath string) (Report, error) {
	cfg, err := t.load(configPath)
	if err != nil {
		return Report{}, err
	}

	writer, err := model.NewWriter(cfg.ExtractionDir, Version)
	if err != nil {
		return Report{}, err
	}

	report, err := t.eachService(ctx, cfg, func(
		service config.Service,
		found analysis,
	) error {
		return writeService(writer, service, found)
	})
	if err != nil {
		return Report{}, err
	}

	if err := writer.Close(); err != nil {
		return Report{}, err
	}

	return report, nil
}

// Check reads every service as Extract does and writes nothing; what is wrong
// with the comments and with the flows they describe is in the report.
func (t Tool) Check(ctx context.Context, configPath string) (Report, error) {
	cfg, err := t.load(configPath)
	if err != nil {
		return Report{}, err
	}

	var services []model.Service

	report, err := t.eachService(ctx, cfg, func(
		service config.Service,
		found analysis,
	) error {
		head := emptyService(service)
		head.EntryPoints = found.entryPoints
		head.Flows = found.flows
		services = append(services, head)

		return nil
	})
	if err != nil {
		return Report{}, err
	}

	result := check.Run(check.Input{
		Services:          services,
		UnresolvedIsError: cfg.FailOnUnresolved,
	})
	report.Errors = slices.Concat(result.Errors, t.collisions(cfg, services))
	report.Warnings = result.Warnings

	return report, nil
}

// collisions asks each configured format what it would refuse to write.
func (t Tool) collisions(
	cfg config.Config,
	services []model.Service,
) []Finding {
	var found []Finding

	for _, output := range cfg.Outputs {
		emitter, _ := t.Emitters.Lookup(output.Format)
		writer, _ := emitter.Prepare(output.Options)

		for _, problem := range writer.Check(model.Extracted{Services: services}) {
			finding := Finding(problem)
			if !slices.Contains(found, finding) {
				found = append(found, finding)
			}
		}
	}

	return found
}

func (t Tool) eachService(
	ctx context.Context,
	cfg config.Config,
	use func(config.Service, analysis) error,
) (Report, error) {
	var report Report

	for _, service := range cfg.Services {
		parser, ok := t.Parsers.Lookup(service.Language)
		if !ok {
			return Report{}, fmt.Errorf("%w %q", errNoParser, service.Language)
		}

		found, err := t.analyze(ctx, cfg, service, parser, &report)
		if err == nil {
			err = use(service, found)
		}

		if err != nil {
			return Report{}, fmt.Errorf("extracting %s: %w", service.Name, err)
		}
	}

	return report, nil
}

func (Tool) analyze(
	ctx context.Context,
	cfg config.Config,
	service config.Service,
	parser lang.Parser,
	report *Report,
) (analysis, error) {
	conventions, ok := parser.(language)
	if !ok {
		return analysis{}, fmt.Errorf(
			"%w %q",
			errNoConventions,
			service.Language,
		)
	}

	files, err := readService(ctx, cfg, service, parser, report)
	if err != nil {
		return analysis{}, err
	}

	found := declare(service, files, report)
	found.flows = flow.Build(flow.Input{
		Files:       files,
		Operations:  found.operations,
		Comments:    found.comments,
		EntryPoints: found.entryPoints,
		Resolver:    resolve.New(files, cfg.ResolveDepth, conventions),
		Watch:       cfg.Watch,
	})

	return found, nil
}

// declare reads the comments of the files of a service.
func declare(
	service config.Service,
	files []model.SourceFile,
	report *Report,
) analysis {
	found := analysis{files: files}

	for _, file := range files {
		read := comments.Read(file)

		found.comments = append(found.comments, read.Comments...)
		found.operations = append(found.operations, read.Operations...)
		found.entryPoints = append(found.entryPoints, read.EntryPoints...)

		for _, problem := range read.Problems {
			report.CommentProblems = append(
				report.CommentProblems,
				CommentProblem{
					Service: service.Name,
					File:    problem.File,
					Line:    problem.Line,
					Message: problem.Message,
				},
			)
		}
	}

	slices.SortStableFunc(found.entryPoints, func(a, b model.EntryPoint) int {
		if byPath := strings.Compare(a.Path, b.Path); byPath != 0 {
			return byPath
		}

		return strings.Compare(a.Method, b.Method)
	})

	report.EntryPoints += len(found.entryPoints)
	report.Operations += len(found.operations)

	return found
}

// readService finds the files of a service and reads them in parallel.
func readService(
	ctx context.Context,
	cfg config.Config,
	service config.Service,
	parser lang.Parser,
	report *Report,
) ([]model.SourceFile, error) {
	paths, err := walk.Files(walk.Options{
		Root:       service.Root,
		Base:       cfg.Dir,
		Ignore:     cfg.Ignore,
		Extensions: parser.Extensions(),
	})
	if err != nil {
		return nil, fmt.Errorf("finding the files: %w", err)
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

	return files, err
}

func writeService(
	writer *model.Writer,
	service config.Service,
	found analysis,
) error {
	head := emptyService(service)
	head.EntryPoints = append(head.EntryPoints, found.entryPoints...)
	head.Operations = append(head.Operations, found.operations...)
	head.Comments = append(head.Comments, found.comments...)
	head.Flows = append(head.Flows, found.flows...)

	output, err := writer.Service(head)
	if err != nil {
		return err
	}

	for _, file := range found.files {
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
		Flows:       []model.Flow{},
		Comments:    []model.Comment{},
	}
}
