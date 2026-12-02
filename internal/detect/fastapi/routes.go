package fastapi

import (
	"slices"
	"strings"

	"github.com/kasir-barati/archdescribe/internal/model"
)

// collectRoutes finds the functions decorated as routes of an app or router.
func (a *analysis) collectRoutes() {
	for _, file := range a.input.Files {
		for _, symbol := range file.Symbols {
			if symbol.Kind != model.Function {
				continue
			}

			for _, decorator := range symbol.Decorators {
				a.route(file.Path, symbol, decorator)
			}
		}
	}
}

func (a *analysis) route(
	file string,
	symbol model.Symbol,
	decorator model.Decorator,
) {
	index := strings.LastIndex(decorator.Name, ".")
	if index < 0 {
		return
	}

	method := decorator.Name[index+1:]
	if !slices.Contains(httpMethods(), method) {
		return
	}

	scope := parent(symbol.Qualified)

	owner, reason := a.find(file, scope, decorator.Name[:index])
	if owner == nil {
		a.unresolved(file, decorator.Line, reason)

		return
	}

	path, ok := a.routePath(file, scope, decorator)
	if !ok {
		return
	}

	owner.routes = append(owner.routes, route{
		symbol:  symbol,
		file:    file,
		method:  strings.ToUpper(method),
		path:    path,
		summary: a.summary(file, scope, symbol, decorator),
		hidden:  a.hidden(file, scope, decorator),
	})
}

func (a *analysis) routePath(
	file, scope string,
	decorator model.Decorator,
) (string, bool) {
	written, found := argument(decorator.Arguments, pathKeyword)

	if !found {
		for _, candidate := range decorator.Arguments {
			if candidate.Name == "" {
				written, found = candidate.Value, true

				break
			}
		}
	}

	if !found {
		a.unresolved(file, decorator.Line, decorator.Name+" has no path")

		return "", false
	}

	value := a.input.Resolver.Value(file, scope, written)
	if !value.Resolved() {
		a.unresolved(
			file, decorator.Line, "path "+written+": "+value.Reason,
		)

		return "", false
	}

	return value.Text, true
}

// summary is the summary keyword of the decorator, else the first line of
// the docstring.
func (a *analysis) summary(
	file, scope string,
	symbol model.Symbol,
	decorator model.Decorator,
) string {
	if written, found := argument(decorator.Arguments, summaryKeyword); found {
		if value := a.input.Resolver.Value(
			file,
			scope,
			written,
		); value.Resolved() {
			return value.Text
		}
	}

	return firstLine(symbol.Doc)
}

// hidden is true when the route is left out of the API description.
func (*analysis) hidden(_, _ string, decorator model.Decorator) bool {
	written, found := argument(decorator.Arguments, schemaKeyword)

	return found && written == falseLiteral
}

// walk emits the routes of n and of every router below it, with the prefixes
// of the routers and of the includes on the way down.
func (a *analysis) walk(n *node, prefix string, onPath map[*node]bool) {
	full := prefix + n.prefix

	for _, candidate := range n.routes {
		path := full + candidate.path

		a.result.EntryPoints = append(a.result.EntryPoints, model.EntryPoint{
			ID:      candidate.method + " " + path,
			Kind:    model.HTTP,
			Method:  candidate.method,
			Path:    path,
			Handler: candidate.symbol.Qualified,
			Summary: candidate.summary,
			Hidden:  candidate.hidden,
			Location: model.Location{
				File: candidate.file,
				Line: candidate.symbol.Line,
			},
		})
	}

	for _, child := range n.includes {
		if onPath[child.child] {
			continue
		}

		onPath[child.child] = true

		a.walk(child.child, full+child.prefix, onPath)

		delete(onPath, child.child)
	}
}
