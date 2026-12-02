package python

import (
	"github.com/odvcencio/gotreesitter"

	"github.com/kasir-barati/archdescribe/internal/model"
)

func (e *extractor) decorated(node *gotreesitter.Node, sc scope) {
	var decorators []model.Decorator

	for i := range node.ChildCount() {
		child := node.Child(i)
		if child.Type(e.language) == "decorator" {
			decorators = append(decorators, e.decorator(child, sc))
		}
	}

	definition := e.field(node, "definition")
	if definition == nil {
		return
	}

	e.definition(definition, sc, decorators)
}

func (e *extractor) decorator(
	node *gotreesitter.Node,
	sc scope,
) model.Decorator {
	decorator := model.Decorator{Line: line(node)}

	expression := e.firstExpression(node)
	if expression == nil {
		return decorator
	}

	if expression.Type(e.language) != nodeCall {
		decorator.Name = e.text(expression)
		e.visit(expression, sc)

		return decorator
	}

	decorator.Name = e.calleeText(expression)
	decorator.Arguments = e.arguments(e.field(expression, "arguments"))
	e.children(expression, sc)

	return decorator
}

func (e *extractor) firstExpression(
	node *gotreesitter.Node,
) *gotreesitter.Node {
	for i := range node.NamedChildCount() {
		child := node.NamedChild(i)
		if child.Type(e.language) != nodeComment {
			return child
		}
	}

	return nil
}

func (e *extractor) definition(
	node *gotreesitter.Node,
	sc scope,
	decorators []model.Decorator,
) {
	name := e.field(node, "name")
	if name == nil {
		e.children(node, sc)

		return
	}

	symbol := model.Symbol{
		Kind:       e.symbolKind(node, sc),
		Name:       e.text(name),
		Line:       line(node),
		EndLine:    int(node.EndPoint().Row) + 1,
		Decorators: decorators,
	}
	symbol.Qualified = qualify(sc.qualified, symbol.Name)

	symbol.Doc = e.docstring(e.field(node, "body"))

	if symbol.Kind == model.Class {
		symbol.Bases = e.bases(e.field(node, "superclasses"))
	} else {
		symbol.Async = node.ChildCount() > 0 &&
			node.Child(0).Type(e.language) == "async"

		symbol.Parameters = e.parameters(e.field(node, "parameters"))

		if returns := e.field(node, "return_type"); returns != nil {
			symbol.Returns = e.text(returns)
		}
	}

	e.file.Symbols = append(e.file.Symbols, symbol)
	e.children(node, scope{qualified: symbol.Qualified, kind: symbol.Kind})
}

// docstring is the plain string a body starts with, between its quotes.
func (e *extractor) docstring(body *gotreesitter.Node) string {
	if body == nil || body.NamedChildCount() == 0 {
		return ""
	}

	text := body.NamedChild(0)
	if text.Type(e.language) == "expression_statement" &&
		text.NamedChildCount() > 0 {
		text = text.NamedChild(0)
	}

	if text.Type(e.language) != nodeString {
		return ""
	}

	doc, _ := e.stringLiteral(text)

	return doc
}

func (e *extractor) symbolKind(
	node *gotreesitter.Node,
	sc scope,
) model.SymbolKind {
	switch {
	case node.Type(e.language) == "class_definition":
		return model.Class
	case sc.kind == model.Class:
		return model.Method
	default:
		return model.Function
	}
}

func qualify(enclosing, name string) string {
	if enclosing == "" {
		return name
	}

	return enclosing + "." + name
}

func (e *extractor) bases(node *gotreesitter.Node) []string {
	if node == nil {
		return nil
	}

	var bases []string

	for i := range node.NamedChildCount() {
		child := node.NamedChild(i)

		switch child.Type(e.language) {
		case "keyword_argument", nodeComment:
		default:
			bases = append(bases, e.text(child))
		}
	}

	return bases
}
