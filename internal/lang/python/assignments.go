package python

import (
	"strings"

	"github.com/odvcencio/gotreesitter"

	"github.com/kasir-barati/archdescribe/internal/model"
)

const (
	nodeAwait = "await"
	selfName  = "self"
)

// assignment records what an assignment declares (a constant at module level
// or in a class body, a field of a class), then reads inside it. A call that is the whole right side, awaited or not,
// remembers the name it is assigned to, wherever the assignment is.
func (e *extractor) assignment(node *gotreesitter.Node, sc scope) {
	left, right := e.field(node, "left"), e.field(node, "right")
	if left == nil {
		e.children(node, sc)

		return
	}

	assigned := ""
	if left.Type(e.language) == nodeIdentifier {
		assigned = e.text(left)
	}

	e.recordAssignment(node, left, right, sc, assigned)

	for i := range node.ChildCount() {
		child := node.Child(i)

		if right != nil && assigned != "" && sameNode(child, right) {
			e.assignedValue(child, sc, assigned)

			continue
		}

		e.visit(child, sc)
	}
}

func sameNode(a, b *gotreesitter.Node) bool {
	return a.StartByte() == b.StartByte() && a.EndByte() == b.EndByte()
}

func (e *extractor) recordAssignment(
	node, left, right *gotreesitter.Node,
	sc scope,
	assigned string,
) {
	annotation := ""
	if declared := e.field(node, "type"); declared != nil {
		annotation = e.text(declared)
	}

	value := ""
	if right != nil {
		value = e.text(right)
	}

	switch {
	case assigned != "":
		e.recordName(node, right, sc, assigned, annotation, value)
	case left.Type(e.language) == nodeAttribute && sc.kind == model.Method &&
		e.text(e.field(left, "object")) == selfName:
		e.file.Attributes = append(e.file.Attributes, model.Attribute{
			Name:       e.text(e.field(left, "attribute")),
			In:         sc.qualified,
			Annotation: annotation,
			Value:      value,
			Line:       line(node),
		})
	}
}

func (e *extractor) recordName(
	node, right *gotreesitter.Node,
	sc scope,
	name, annotation, value string,
) {
	if sc.kind == model.Class && (annotation != "" || right != nil) {
		e.file.Attributes = append(e.file.Attributes, model.Attribute{
			Name:       name,
			In:         sc.qualified,
			Annotation: annotation,
			Value:      value,
			Line:       line(node),
		})
	}

	if right == nil {
		return
	}

	kind, text := e.value(right)
	if inFunction(sc) && !worthKeeping(kind, text) {
		return
	}

	e.file.Constants = append(e.file.Constants, model.Constant{
		Name:      name,
		Qualified: qualify(sc.qualified, name),
		Kind:      kind,
		Value:     text,
		Line:      line(node),
	})
}

func inFunction(sc scope) bool {
	return sc.kind == model.Function || sc.kind == model.Method
}

// worthKeeping says whether the value of a variable of a function is kept:
// plain strings, numbers and names, and strings with values inside them. Any
// other expression is only an expression, which would fill the extracted
// files with every assignment of the code.
func worthKeeping(kind model.ValueKind, text string) bool {
	if kind != model.ExpressionValue {
		return true
	}

	quote := strings.IndexAny(text, `"'`)

	return quote > 0 && isFormatPrefix(text[:quote])
}

// assignedValue reads the right side of an assignment to a name: a call, or
// an awaited call, is recorded as assigned to it.
func (e *extractor) assignedValue(
	node *gotreesitter.Node,
	sc scope,
	name string,
) {
	switch node.Type(e.language) {
	case nodeCall:
		e.callAssigned(node, sc, name)
	case nodeAwait:
		for i := range node.ChildCount() {
			child := node.Child(i)

			if child.Type(e.language) == nodeCall {
				e.callAssigned(child, sc, name)

				continue
			}

			e.visit(child, sc)
		}
	default:
		e.visit(node, sc)
	}
}

// aliased reads "expression as name" of a with statement: a call is recorded
// as assigned to the name.
func (e *extractor) aliased(node *gotreesitter.Node, sc scope) {
	var (
		call  *gotreesitter.Node
		alias string
	)

	for i := range node.NamedChildCount() {
		child := node.NamedChild(i)

		switch child.Type(e.language) {
		case nodeCall:
			call = child
		case "as_pattern_target":
			alias = e.text(child)
		}
	}

	for i := range node.ChildCount() {
		child := node.Child(i)

		if call != nil && alias != "" && sameNode(child, call) {
			e.callAssigned(child, sc, alias)

			continue
		}

		e.visit(child, sc)
	}
}

// parameters lists the named parameters of a function with their types.
func (e *extractor) parameters(node *gotreesitter.Node) []model.Parameter {
	if node == nil {
		return nil
	}

	var parameters []model.Parameter

	for i := range node.NamedChildCount() {
		parameter := node.NamedChild(i)

		switch parameter.Type(e.language) {
		case nodeIdentifier:
			parameters = append(
				parameters,
				model.Parameter{Name: e.text(parameter)},
			)
		case "typed_parameter":
			parameters = append(parameters, model.Parameter{
				Name:       e.text(parameter.NamedChild(0)),
				Annotation: e.annotation(parameter),
			})
		case "default_parameter":
			parameters = append(parameters, model.Parameter{
				Name: e.text(e.field(parameter, "name")),
			})
		case "typed_default_parameter":
			parameters = append(parameters, model.Parameter{
				Name:       e.text(e.field(parameter, "name")),
				Annotation: e.annotation(parameter),
			})
		}
	}

	return parameters
}

func (e *extractor) annotation(node *gotreesitter.Node) string {
	if declared := e.field(node, "type"); declared != nil {
		return e.text(declared)
	}

	return ""
}
