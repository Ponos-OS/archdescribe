package python

import (
	"github.com/odvcencio/gotreesitter"

	"github.com/kasir-barati/archdescribe/internal/model"
)

const (
	nodeElif = "elif_clause"
	nodeElse = "else_clause"
	elseText = "else"
)

// branches records the arms of an if statement: the if, each elif and the
// else, with the lines of their code.
func (e *extractor) branches(node *gotreesitter.Node, sc scope) {
	e.branch(node, sc, e.field(node, "condition"), e.field(node, "consequence"))

	for i := range node.ChildCount() {
		arm := node.Child(i)

		switch arm.Type(e.language) {
		case nodeElif:
			e.branch(
				arm,
				sc,
				e.field(arm, "condition"),
				e.field(arm, "consequence"),
			)
		case nodeElse:
			e.branch(arm, sc, nil, e.field(arm, "body"))
		}
	}
}

func (e *extractor) branch(
	arm *gotreesitter.Node,
	sc scope,
	condition, body *gotreesitter.Node,
) {
	if body == nil {
		return
	}

	text := elseText
	if condition != nil {
		text = e.text(condition)
	}

	e.file.Branches = append(e.file.Branches, model.Branch{
		In:        sc.qualified,
		Line:      line(arm),
		EndLine:   lastLine(body),
		Condition: text,
	})
}

// lastLine is the line a node's last character is on.
func lastLine(node *gotreesitter.Node) int {
	end := node.EndPoint()
	if end.Column == 0 && end.Row > 0 {
		return int(end.Row)
	}

	return int(end.Row) + 1
}
