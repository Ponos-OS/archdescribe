// Package lang defines what a language is to the tool: something that turns
// the text of a source file into the facts the rest of the pipeline works on.
package lang

import (
	"slices"

	"github.com/kasir-barati/archdescribe/internal/model"
)

// Parser reads the files of one language. It is safe for concurrent use.
type Parser interface {
	Language() string
	// Extensions lists the file extensions it reads, dot included.
	Extensions() []string
	// Parse reads one file. A file with syntax errors is not an error: the
	// errors are listed in the result and everything else is still extracted.
	Parse(path string, source []byte) (model.SourceFile, error)
}

// Registry holds the languages in effect.
type Registry struct {
	parsers map[string]Parser
}

func NewRegistry(parsers ...Parser) Registry {
	registry := Registry{parsers: map[string]Parser{}}
	for _, parser := range parsers {
		registry.parsers[parser.Language()] = parser
	}

	return registry
}

func (r Registry) Lookup(language string) (Parser, bool) {
	parser, ok := r.parsers[language]

	return parser, ok
}

func (r Registry) Languages() []string {
	languages := make([]string, 0, len(r.parsers))
	for language := range r.parsers {
		languages = append(languages, language)
	}

	slices.Sort(languages)

	return languages
}
