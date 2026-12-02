// Package flow builds, for each entry point of a service, what happens when
// it is called: it walks the calls from the handler through the functions of
// the project, binds the arguments of each call to the parameters of what it
// calls, and collects the operations the comments declare, in execution order.
// It knows no language; what a name or a value means comes from the resolver.
package flow

import (
	"slices"
	"strings"

	"github.com/kasir-barati/archdescribe/internal/model"
	"github.com/kasir-barati/archdescribe/internal/resolve"
)

const (
	// DefaultDepth is how many calls deep a walk goes from the handler.
	DefaultDepth = 12
	// maxOperations stops a walk that fans out without end.
	maxOperations = 1000
)

// Input is what a service gives to Build.
type Input struct {
	Files       []model.SourceFile
	Operations  []model.Operation
	Comments    []model.Comment
	EntryPoints []model.EntryPoint
	Resolver    *resolve.Resolver
	Depth       int
	// Watch are the packages whose calls a flow reports when no comment
	// covers them.
	Watch []string
}

type event struct {
	line      int
	operation *model.Operation
	call      *model.Call
}

type builder struct {
	resolver *resolve.Resolver
	depth    int
	watch    []string
	// events are, for each function, its calls and the statement-level
	// operations in it, in source order.
	events map[resolve.Target][]event
	// wrappers are the operations declared on a whole function.
	wrappers map[resolve.Target][]model.Operation
	// ignored are the functions a flow does not enter.
	ignored  map[resolve.Target]bool
	branches map[resolve.Target][]model.Branch
	// whens are the when comments.
	whens []whenComment
	// dry are the functions found to lead to no operation.
	dry map[resolve.Target]bool
	// classes are the classes of the project: calling one makes an instance,
	// and its body is a definition, not something that runs.
	classes map[resolve.Target]bool
	// skipped are the lines of the statements a does or an ignore comment
	// stands for: the calls on them are not entered.
	skipped map[resolve.Target]lineSet
}

// whenComment names the arm of an if that starts between the comment and the
// first code line it covers, which is inside the arm.
type whenComment struct {
	file  string
	above int
	from  int
	title string
}

// Build walks every entry point of a service.
func Build(input Input) []model.Flow {
	b := newBuilder(input)
	flows := make([]model.Flow, 0, len(input.EntryPoints))

	for _, entry := range input.EntryPoints {
		flows = append(flows, b.walk(entry))
	}

	return flows
}

func newBuilder(input Input) *builder {
	depth := input.Depth
	if depth <= 0 {
		depth = DefaultDepth
	}

	b := &builder{
		resolver: input.Resolver,
		depth:    depth,
		watch:    input.Watch,
		events:   map[resolve.Target][]event{},
		wrappers: map[resolve.Target][]model.Operation{},
		ignored:  map[resolve.Target]bool{},
		branches: map[resolve.Target][]model.Branch{},
		dry:      map[resolve.Target]bool{},
		skipped:  map[resolve.Target]lineSet{},
		classes:  map[resolve.Target]bool{},
	}

	b.indexComments(input)
	b.indexFiles(input.Files)

	for target := range b.events {
		slices.SortStableFunc(b.events[target], compareEvents)
	}

	return b
}

func compareEvents(a, b event) int {
	if a.line != b.line {
		return a.line - b.line
	}

	return boolRank(b.operation != nil) - boolRank(a.operation != nil)
}

func boolRank(value bool) int {
	if value {
		return 1
	}

	return 0
}

func (b *builder) indexComments(input Input) {
	for _, comment := range input.Comments {
		switch comment.Tag {
		case "when":
			b.whens = append(b.whens, whenComment{
				file:  comment.Location.File,
				above: comment.Location.Line,
				from:  comment.Covers.From,
				title: comment.Attributes["title"],
			})
		case "ignore":
			b.ignore(comment)
		}
	}

	for index := range input.Operations {
		operation := input.Operations[index]
		file := operation.Location.File

		if operation.Covers.Symbol != "" {
			target := resolve.Target{
				File:   file,
				Symbol: operation.Covers.Symbol,
			}
			b.wrappers[target] = append(b.wrappers[target], operation)

			continue
		}

		target := resolve.Target{File: file, Symbol: operation.In}
		b.events[target] = append(b.events[target], event{
			line: operation.Covers.From, operation: &input.Operations[index],
		})
		b.skipped[target] = append(b.skipped[target], operation.Covers)
	}
}

func (b *builder) ignore(comment model.Comment) {
	file := comment.Location.File

	if comment.Covers.Symbol != "" {
		b.ignored[resolve.Target{File: file, Symbol: comment.Covers.Symbol}] = true

		return
	}

	target := resolve.Target{File: file, Symbol: comment.In}
	b.skipped[target] = append(b.skipped[target], comment.Covers)
}

func (b *builder) indexFiles(files []model.SourceFile) {
	for _, file := range files {
		for _, symbol := range file.Symbols {
			if symbol.Kind == model.Class {
				b.classes[resolve.Target{File: file.Path, Symbol: symbol.Qualified}] = true
			}
		}

		for index := range file.Calls {
			call := &file.Calls[index]
			target := resolve.Target{File: file.Path, Symbol: call.In}

			if call.In == "" || b.skipped[target].has(call.Line) {
				continue
			}

			b.events[target] = append(
				b.events[target], event{line: call.Line, call: call},
			)
		}

		for _, branch := range file.Branches {
			target := resolve.Target{File: file.Path, Symbol: branch.In}
			b.branches[target] = append(b.branches[target], branch)
		}
	}
}

type lineSet []model.Span

func (s lineSet) has(line int) bool {
	return slices.ContainsFunc(s, func(span model.Span) bool {
		return span.From <= line && line <= span.To
	})
}

func (b *builder) conditions(from resolve.Target, line int) []string {
	var arms []model.Branch

	for _, branch := range b.branches[from] {
		if branch.Line <= line && line <= branch.EndLine {
			arms = append(arms, branch)
		}
	}

	slices.SortFunc(
		arms,
		func(x, y model.Branch) int { return x.Line - y.Line },
	)

	titles := make([]string, 0, len(arms))

	for _, arm := range arms {
		titles = append(titles, b.title(from.File, arm))
	}

	return titles
}

func join(conditions []string) string {
	return strings.Join(conditions, " and ")
}

// title is what an arm is called: the when comment right above it, or its
// condition as written.
func (b *builder) title(file string, arm model.Branch) string {
	for _, when := range slices.Backward(b.whens) {
		if when.file == file && when.above < arm.Line && arm.Line <= when.from {
			return when.title
		}
	}

	return arm.Condition
}
