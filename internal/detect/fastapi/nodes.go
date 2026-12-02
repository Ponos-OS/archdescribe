package fastapi

import (
	"strings"

	"github.com/kasir-barati/archdescribe/internal/model"
	"github.com/kasir-barati/archdescribe/internal/resolve"
)

// collectNodes finds every variable assigned from a call that creates an app
// or a router, wherever the assignment is.
func (a *analysis) collectNodes() {
	for _, file := range a.input.Files {
		for _, call := range file.Calls {
			if call.AssignedTo == "" {
				continue
			}

			app, ok := a.createdType(file.Path, call)
			if !ok {
				continue
			}

			key := resolve.Target{
				File:   file.Path,
				Symbol: qualify(call.In, call.AssignedTo),
			}
			created := &node{key: key, app: app}

			created.prefix = a.prefix(file.Path, call, call.Arguments)
			a.nodes[key] = created
		}
	}
}

// createdType says whether the call creates an app (true) or a router
// (false); ok is false when it creates neither. A project function counts
// when it is declared to return one.
func (a *analysis) createdType(
	file string,
	call model.Call,
) (app, ok bool) {
	reference := a.input.Resolver.Reference(file, call.In, call.Callee)

	switch reference.Kind {
	case resolve.External:
		return isApp(reference.External), appTypes()[reference.External]
	case resolve.ProjectSymbol:
		symbol := a.symbols[reference.Target]
		if symbol.Returns == "" {
			return false, false
		}

		returned := a.input.Resolver.Reference(
			reference.Target.File,
			parent(symbol.Qualified),
			symbol.Returns,
		)

		return isApp(returned.External), appTypes()[returned.External]
	case resolve.Unknown, resolve.ProjectVariable:
	}

	return false, false
}

func isApp(external string) bool {
	return strings.HasSuffix(external, "FastAPI")
}

// prefix reads the prefix keyword of a call; it is empty when the call has
// none. A prefix that cannot be read is reported.
func (a *analysis) prefix(
	file string,
	call model.Call,
	arguments []model.Argument,
) string {
	written, found := argument(arguments, prefixKeyword)
	if !found {
		return ""
	}

	value := a.input.Resolver.Value(file, call.In, written)
	if !value.Resolved() {
		a.unresolved(file, call.Line, "prefix "+written+": "+value.Reason)

		return ""
	}

	return value.Text
}

// find returns the app or router that expr names where it is written: a
// variable of an enclosing function, or one the file imports or defines.
func (a *analysis) find(file, scope, expr string) (*node, string) {
	if !strings.Contains(expr, ".") {
		for current := scope; ; current = parent(current) {
			key := resolve.Target{File: file, Symbol: qualify(current, expr)}
			if found, ok := a.nodes[key]; ok {
				return found, ""
			}

			if current == "" {
				break
			}
		}
	}

	reference := a.input.Resolver.Reference(file, scope, expr)
	if reference.Kind != resolve.ProjectVariable {
		return nil, expr + " is not an app or router of the project: " +
			reference.Reason
	}

	found, ok := a.nodes[reference.Target]
	if !ok {
		return nil, expr + " is not created by FastAPI() or APIRouter()"
	}

	return found, ""
}

// collectIncludes links each router to the app or router that includes it.
func (a *analysis) collectIncludes() {
	for _, file := range a.input.Files {
		for _, call := range file.Calls {
			receiver, isInclude := strings.CutSuffix(call.Callee, includeRouter)
			if !isInclude {
				continue
			}

			a.include(file, call, receiver)
		}
	}
}

func (a *analysis) include(
	file model.SourceFile,
	call model.Call,
	receiver string,
) {
	parentNode, reason := a.find(file.Path, call.In, receiver)
	if parentNode == nil {
		a.unresolved(file.Path, call.Line, reason)

		return
	}

	written, found := includedRouter(call)
	if !found {
		a.unresolved(file.Path, call.Line, "include_router has no router")

		return
	}

	prefix := a.prefix(file.Path, call, call.Arguments)

	for _, item := range loopItems(file, call, written) {
		child, reason := a.find(file.Path, call.In, item)
		if child == nil {
			a.unresolved(file.Path, call.Line, reason)

			continue
		}

		parentNode.includes = append(
			parentNode.includes,
			include{child: child, prefix: prefix},
		)
	}
}

func includedRouter(call model.Call) (string, bool) {
	if written, found := argument(call.Arguments, routerArgument); found {
		return written, true
	}

	for _, candidate := range call.Arguments {
		if candidate.Name == "" {
			return candidate.Value, true
		}
	}

	return "", false
}

// loopItems expands a loop variable into the names the loop goes over, when
// the call is inside the loop.
func loopItems(
	file model.SourceFile,
	call model.Call,
	written string,
) []string {
	for _, loop := range file.Loops {
		if loop.Variable == written && loop.In == call.In &&
			call.Line >= loop.Line && call.Line <= loop.EndLine {
			return loop.Items
		}
	}

	return []string{written}
}
