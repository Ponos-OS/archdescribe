// Package python reads Python files with a pure Go tree-sitter runtime, so
// the tool stays one static binary that needs no C toolchain.
package python

import (
	"fmt"

	"github.com/odvcencio/gotreesitter"
	grammar "github.com/odvcencio/gotreesitter/grammars/python"

	"github.com/kasir-barati/archdescribe/internal/model"
)

type Parser struct {
	language *gotreesitter.Language
	pool     *gotreesitter.ParserPool
}

func New() *Parser {
	language := grammar.Language()

	return &Parser{
		language: language,
		pool:     gotreesitter.NewParserPool(language),
	}
}

func (*Parser) Language() string { return "python" }

func (*Parser) Extensions() []string { return []string{".py"} }

func (p *Parser) Parse(path string, source []byte) (model.SourceFile, error) {
	tree, err := p.pool.Parse(source)
	if err != nil {
		return model.SourceFile{}, fmt.Errorf("parsing %s: %w", path, err)
	}

	defer tree.Release()

	e := newExtractor(p.language, source, path)
	e.visit(tree.RootNode(), scope{})

	return e.file, nil
}
