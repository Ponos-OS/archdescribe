package python

import (
	"github.com/odvcencio/gotreesitter"

	"github.com/kasir-barati/archdescribe/internal/model"
)

// loop records a loop over a fixed list of plain names, then reads inside it
// as usual. Any other loop is only read inside.
func (e *extractor) loop(node *gotreesitter.Node, sc scope) {
	variable, list := e.field(node, "left"), e.field(node, "right")

	if variable != nil && list != nil &&
		variable.Type(e.language) == nodeIdentifier {
		if items, ok := e.plainNames(list); ok {
			e.file.Loops = append(e.file.Loops, model.Loop{
				Variable: e.text(variable),
				Items:    items,
				In:       sc.qualified,
				Line:     line(node),
				EndLine:  int(node.EndPoint().Row) + 1,
			})
		}
	}

	e.children(node, sc)
}

// plainNames reads (a, b.c, d) or [a, b] when every item is a dotted name.
func (e *extractor) plainNames(node *gotreesitter.Node) ([]string, bool) {
	switch node.Type(e.language) {
	case "tuple", "list":
	default:
		return nil, false
	}

	items := make([]string, 0, node.NamedChildCount())

	for i := range node.NamedChildCount() {
		item := node.NamedChild(i)

		switch item.Type(e.language) {
		case nodeComment:
		case nodeIdentifier, nodeAttribute:
			items = append(items, e.text(item))
		default:
			return nil, false
		}
	}

	return items, len(items) > 0
}
