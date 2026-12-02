package python

import (
	"strings"

	"github.com/odvcencio/gotreesitter"

	"github.com/kasir-barati/archdescribe/internal/model"
)

const (
	nodeIdentifier = "identifier"
	nodeAttribute  = "attribute"
)

func (e *extractor) value(node *gotreesitter.Node) (model.ValueKind, string) {
	switch node.Type(e.language) {
	case nodeString:
		if text, ok := e.stringLiteral(node); ok {
			return model.StringValue, text
		}
	case "integer", "float":
		return model.NumberValue, e.text(node)
	case nodeIdentifier, nodeAttribute:
		return model.NameValue, e.text(node)
	}

	return model.ExpressionValue, e.text(node)
}

// stringLiteral returns the text between the quotes of a plain string. An
// f-string, a bytes literal and a string with an interpolation are not
// constants, since their value is not in the source.
func (e *extractor) stringLiteral(node *gotreesitter.Node) (string, bool) {
	for i := range node.ChildCount() {
		if node.Child(i).Type(e.language) == "interpolation" {
			return "", false
		}
	}

	raw := node.Text(e.source)

	quote := strings.IndexAny(raw, `"'`)
	if quote < 0 || strings.ContainsAny(strings.ToLower(raw[:quote]), "fb") {
		return "", false
	}

	body := raw[quote:]
	width := 1

	if len(body) >= 2*tripleQuote &&
		(strings.HasPrefix(body, `"""`) || strings.HasPrefix(body, "'''")) {
		width = tripleQuote
	}

	if len(body) < 2*width {
		return "", false
	}

	return truncate(body[width : len(body)-width]), true
}
