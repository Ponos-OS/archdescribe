package comments

import (
	"slices"
	"strconv"

	"github.com/kasir-barati/archdescribe/internal/model"
)

// maxGap is how many lines may separate a comment from the code it is about:
// one blank line is fine.
const maxGap = 2

func itoa(number int) string { return strconv.Itoa(number) }

// codeLines lists, sorted, the lines where something the parser read starts.
func codeLines(file model.SourceFile) []int {
	var lines []int

	for _, symbol := range file.Symbols {
		lines = append(lines, symbol.Line)

		for _, decorator := range symbol.Decorators {
			lines = append(lines, decorator.Line)
		}
	}

	for _, call := range file.Calls {
		lines = append(lines, call.Line)
	}

	for _, constant := range file.Constants {
		lines = append(lines, constant.Line)
	}

	for _, attribute := range file.Attributes {
		lines = append(lines, attribute.Line)
	}

	for _, imported := range file.Imports {
		lines = append(lines, imported.Line)
	}

	slices.Sort(lines)

	return slices.Compact(lines)
}

// firstLine is the line a symbol starts on, its decorators included.
func firstLine(symbol model.Symbol) int {
	first := symbol.Line

	for _, decorator := range symbol.Decorators {
		first = min(first, decorator.Line)
	}

	return first
}

// codeAfter is the code a comment that ends on line after is about: the
// function that starts on the next line of code, or that line.
func (r *reader) codeAfter(after int) (model.Span, bool) {
	index, _ := slices.BinarySearch(r.codeLines, after+1)
	if index >= len(r.codeLines) || r.codeLines[index]-after > maxGap {
		return model.Span{}, false
	}

	next := r.codeLines[index]

	for _, symbol := range r.file.Symbols {
		if firstLine(symbol) == next {
			return model.Span{
				Symbol: symbol.Qualified,
				From:   next,
				To:     symbol.EndLine,
			}, true
		}
	}

	return model.Span{From: next, To: next}, true
}

// enclosing is the innermost symbol the line is in, empty at module level.
func (r *reader) enclosing(line int) string {
	found := ""
	foundLine := 0

	for _, symbol := range r.file.Symbols {
		if symbol.Line <= line && line <= symbol.EndLine &&
			symbol.Line >= foundLine {
			found, foundLine = symbol.Qualified, symbol.Line
		}
	}

	return found
}

func (r *reader) symbol(qualified string) (model.Symbol, bool) {
	for _, symbol := range r.file.Symbols {
		if symbol.Qualified == qualified {
			return symbol, true
		}
	}

	return model.Symbol{}, false
}
