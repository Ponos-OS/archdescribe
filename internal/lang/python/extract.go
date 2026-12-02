package python

import (
	"strings"

	"github.com/odvcencio/gotreesitter"

	"github.com/kasir-barati/archdescribe/internal/model"
)

const (
	nodeComment     = "comment"
	nodeCall        = "call"
	nodeString      = "string"
	maxTextBytes    = 512
	maxSyntaxErrors = 5
)

type scope struct {
	qualified string
	kind      model.SymbolKind
}

type extractor struct {
	language *gotreesitter.Language
	source   []byte
	file     model.SourceFile
}

func newExtractor(
	language *gotreesitter.Language,
	source []byte,
	path string,
) *extractor {
	return &extractor{
		language: language,
		source:   source,
		file: model.SourceFile{
			Path:         path,
			Symbols:      []model.Symbol{},
			Imports:      []model.Import{},
			Calls:        []model.Call{},
			Constants:    []model.Constant{},
			Attributes:   []model.Attribute{},
			Branches:     []model.Branch{},
			Comments:     []model.RawComment{},
			SyntaxErrors: []model.SyntaxError{},
		},
	}
}

func line(node *gotreesitter.Node) int {
	return int(node.StartPoint().Row) + 1
}

func (e *extractor) text(node *gotreesitter.Node) string {
	return truncate(node.Text(e.source))
}

func truncate(text string) string {
	if len(text) <= maxTextBytes {
		return text
	}

	return strings.ToValidUTF8(text[:maxTextBytes], "") + "…"
}

func (e *extractor) field(
	node *gotreesitter.Node,
	name string,
) *gotreesitter.Node {
	return node.ChildByFieldName(name, e.language)
}

func (e *extractor) visit(node *gotreesitter.Node, sc scope) {
	e.recordSyntaxError(node)

	switch node.Type(e.language) {
	case "decorated_definition":
		e.decorated(node, sc)
	case "function_definition", "class_definition":
		e.definition(node, sc, nil)
	case "import_statement":
		e.importStatement(node)
	case "import_from_statement":
		e.importFrom(node)
	case nodeCall:
		e.call(node, sc)
	case "assignment":
		e.assignment(node, sc)
	case "if_statement":
		e.branches(node, sc)
		e.children(node, sc)
	case "as_pattern":
		e.aliased(node, sc)
	case nodeComment:
		e.file.Comments = append(
			e.file.Comments,
			model.RawComment{
				Text:    node.Text(e.source),
				Content: commentContent(node.Text(e.source)),
				Line:    line(node),
			},
		)
	default:
		e.children(node, sc)
	}
}

func (e *extractor) children(node *gotreesitter.Node, sc scope) {
	for i := range node.ChildCount() {
		e.visit(node.Child(i), sc)
	}
}

func (e *extractor) recordSyntaxError(node *gotreesitter.Node) {
	if len(e.file.SyntaxErrors) >= maxSyntaxErrors {
		return
	}

	switch {
	case node.IsError():
		e.file.SyntaxErrors = append(
			e.file.SyntaxErrors,
			model.SyntaxError{Line: line(node), Message: "syntax error"},
		)
	case node.IsMissing():
		e.file.SyntaxErrors = append(e.file.SyntaxErrors, model.SyntaxError{
			Line:    line(node),
			Message: "missing " + node.Type(e.language),
		})
	}
}
