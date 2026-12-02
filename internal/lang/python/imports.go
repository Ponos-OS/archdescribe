package python

import (
	"github.com/odvcencio/gotreesitter"

	"github.com/kasir-barati/archdescribe/internal/model"
)

func (e *extractor) importStatement(node *gotreesitter.Node) {
	for i := range node.NamedChildCount() {
		name, alias := e.importedName(node.NamedChild(i))
		if name == "" {
			continue
		}

		e.file.Imports = append(e.file.Imports, model.Import{
			Module: name,
			Alias:  alias,
			Line:   line(node),
		})
	}
}

func (e *extractor) importFrom(node *gotreesitter.Node) {
	statement := model.Import{Line: line(node)}

	if module := e.field(node, "module_name"); module != nil {
		statement.Module = e.text(module)
	}

	for i := range node.ChildCount() {
		child := node.Child(i)

		switch {
		case child.Type(e.language) == "wildcard_import":
			statement.Wildcard = true
		case node.FieldNameForChild(i, e.language) == "name":
			name, alias := e.importedName(child)
			statement.Names = append(
				statement.Names,
				model.ImportedName{Name: name, Alias: alias},
			)
		}
	}

	e.file.Imports = append(e.file.Imports, statement)
}

func (e *extractor) importedName(
	node *gotreesitter.Node,
) (string, string) {
	switch node.Type(e.language) {
	case "dotted_name":
		return e.text(node), ""
	case "aliased_import":
		return e.text(e.field(node, "name")), e.text(e.field(node, "alias"))
	default:
		return "", ""
	}
}
