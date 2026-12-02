package python

import (
	"strings"

	"github.com/odvcencio/gotreesitter"

	"github.com/kasir-barati/archdescribe/internal/model"
)

func (e *extractor) call(node *gotreesitter.Node, sc scope) {
	e.callAssigned(node, sc, "")
}

func (e *extractor) callAssigned(
	node *gotreesitter.Node,
	sc scope,
	assignedTo string,
) {
	e.file.Calls = append(e.file.Calls, model.Call{
		Callee:     e.calleeText(node),
		Arguments:  e.arguments(e.field(node, "arguments")),
		In:         sc.qualified,
		AssignedTo: assignedTo,
		Line:       line(node),
	})
	e.children(node, sc)
}

func (e *extractor) calleeText(call *gotreesitter.Node) string {
	callee := e.field(call, "function")
	if callee == nil {
		return ""
	}

	return truncate(strings.Join(strings.Fields(callee.Text(e.source)), " "))
}

func (e *extractor) arguments(node *gotreesitter.Node) []model.Argument {
	if node == nil {
		return nil
	}

	if node.Type(e.language) != "argument_list" {
		return []model.Argument{{Value: e.text(node)}}
	}

	var arguments []model.Argument

	for i := range node.NamedChildCount() {
		child := node.NamedChild(i)

		switch child.Type(e.language) {
		case nodeComment:
		case "keyword_argument":
			arguments = append(arguments, model.Argument{
				Name:  e.text(e.field(child, "name")),
				Value: e.text(e.field(child, "value")),
			})
		case "list_splat":
			arguments = append(arguments, e.splat("*", child))
		case "dictionary_splat":
			arguments = append(arguments, e.splat("**", child))
		default:
			arguments = append(arguments, model.Argument{Value: e.text(child)})
		}
	}

	return arguments
}

func (e *extractor) splat(
	marker string,
	node *gotreesitter.Node,
) model.Argument {
	value := ""
	if node.NamedChildCount() > 0 {
		value = e.text(node.NamedChild(0))
	}

	return model.Argument{Name: marker, Value: value}
}
