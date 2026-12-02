package comments

import (
	"strings"

	"github.com/kasir-barati/archdescribe/internal/model"
)

// validateDoes checks a does: one kind of operation with its target, the
// system, and, on a function, that every {name} in the target is a parameter.
// An http.call is the exception: its {name}s are those of the route.
func (r *reader) validateDoes(
	attributes map[string]string,
	covers model.Span,
) []string {
	kinds := only(attributes, operationKinds())
	if len(kinds) != 1 {
		return []string{
			"does takes exactly one of " + strings.Join(operationKinds(), ", "),
		}
	}

	var problems []string

	if _, present := attributes[attrVia]; !present {
		problems = append(problems, "does needs via, the system it talks to")
	}

	if covers.Symbol != "" && kinds[0] != string(model.HTTPCall) {
		problems = append(
			problems,
			r.placeholders(attributes[kinds[0]], covers.Symbol)...,
		)
	}

	return problems
}

// placeholders checks that each {name} of a target on a function is one of
// its parameters, which is what each call to it fills in.
func (r *reader) placeholders(target, function string) []string {
	symbol, _ := r.symbol(function)

	var problems []string

	for rest := target; ; {
		open := strings.IndexByte(rest, '{')

		closing := strings.IndexByte(rest, '}')
		if open < 0 || closing < open {
			return problems
		}

		name, _, _ := strings.Cut(strings.TrimSpace(rest[open+1:closing]), ".")
		if !isParameter(symbol, name) {
			problems = append(
				problems,
				"{"+name+"} is not a parameter of "+function,
			)
		}

		rest = rest[closing+1:]
	}
}

func isParameter(symbol model.Symbol, name string) bool {
	for _, parameter := range symbol.Parameters {
		if parameter.Name == name {
			return true
		}
	}

	return false
}

// validateEntry checks an entry: one way a flow starts, above a function.
func (r *reader) validateEntry(
	attributes map[string]string,
	covers model.Span,
) []string {
	problems := r.requireFunction("entry", covers)

	starts := only(attributes, keys(entryKinds()))
	if len(starts) != 1 {
		return append(problems, "entry takes exactly one of "+
			strings.Join(keys(entryKinds()), ", "))
	}

	if starts[0] == kindHTTP {
		if _, _, ok := splitRequest(attributes[kindHTTP]); !ok {
			problems = append(problems, `http is written "METHOD /path"`)
		}
	}

	return problems
}

// splitRequest reads "POST /orders" into its method and its path.
func splitRequest(value string) (string, string, bool) {
	method, path, found := strings.Cut(value, " ")
	if !found || method != strings.ToUpper(method) ||
		!strings.HasPrefix(path, "/") {
		return "", "", false
	}

	return method, path, true
}

// operation is what a valid does declares.
func (*reader) operation(comment model.Comment) model.Operation {
	kind := only(comment.Attributes, operationKinds())[0]

	in := comment.In
	if comment.Covers.Symbol != "" {
		in = comment.Covers.Symbol
	}

	return model.Operation{
		Kind:     model.OperationKind(kind),
		Target:   comment.Attributes[kind],
		System:   comment.Attributes[attrVia],
		Payload:  comment.Attributes[attrPayload],
		Origin:   model.Declared,
		In:       in,
		Covers:   comment.Covers,
		Location: comment.Location,
	}
}

// entryPoint is what a valid entry declares.
func (r *reader) entryPoint(comment model.Comment) model.EntryPoint {
	kind := only(comment.Attributes, keys(entryKinds()))[0]
	value := comment.Attributes[kind]
	method, path := entryKinds()[kind], value

	if kind == "http" {
		method, path, _ = splitRequest(value)
	}

	symbol, _ := r.symbol(comment.Covers.Symbol)

	summary := comment.Attributes[attrTitle]
	if summary == "" {
		summary = firstDocLine(symbol.Doc)
	}

	return model.EntryPoint{
		ID:       method + " " + path,
		Kind:     model.EntryPointKind(kind),
		Method:   method,
		Path:     path,
		Handler:  comment.Covers.Symbol,
		Summary:  summary,
		Origin:   model.Declared,
		Location: model.Location{File: r.file.Path, Line: symbol.Line},
	}
}

func firstDocLine(doc string) string {
	for text := range strings.SplitSeq(doc, "\n") {
		if trimmed := strings.TrimSpace(text); trimmed != "" {
			return trimmed
		}
	}

	return ""
}
