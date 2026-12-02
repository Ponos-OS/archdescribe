package python

import (
	"strings"

	"github.com/odvcencio/gotreesitter"

	"github.com/kasir-barati/archdescribe/internal/model"
)

const (
	nodeIdentifier = "identifier"
	nodeAttribute  = "attribute"
	tripleQuote    = 3
)

// assignment records a name assigned at module level or directly in a class
// body, then looks inside the right side for calls. A call that is the whole
// right side remembers the name it is assigned to, wherever the assignment
// is.
func (e *extractor) assignment(node *gotreesitter.Node, sc scope) {
	left, right := e.field(node, "left"), e.field(node, "right")
	if left == nil || right == nil ||
		left.Type(e.language) != nodeIdentifier {
		e.children(node, sc)

		return
	}

	name := e.text(left)

	if sc.kind != model.Function && sc.kind != model.Method {
		kind, value := e.value(right)

		e.file.Constants = append(e.file.Constants, model.Constant{
			Name:      name,
			Qualified: qualify(sc.qualified, name),
			Kind:      kind,
			Value:     value,
			Line:      line(node),
		})
	}

	for i := range node.ChildCount() {
		child := node.Child(i)

		if child.Type(e.language) == nodeCall &&
			child.StartByte() == right.StartByte() &&
			child.EndByte() == right.EndByte() {
			e.callAssigned(child, sc, name)

			continue
		}

		e.visit(child, sc)
	}
}

func (e *extractor) value(node *gotreesitter.Node) (model.ValueKind, string) {
	switch node.Type(e.language) {
	case "string":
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
