// Package fastapi finds the HTTP entry points of a FastAPI service: the
// routes declared on apps and routers, with the prefixes of the routers and
// of the include_router calls that join them.
package fastapi

import (
	"slices"
	"strings"

	"github.com/kasir-barati/archdescribe/internal/detect"
	"github.com/kasir-barati/archdescribe/internal/model"
	"github.com/kasir-barati/archdescribe/internal/resolve"
)

const (
	name            = "fastapi"
	includeRouter   = ".include_router"
	prefixKeyword   = "prefix"
	pathKeyword     = "path"
	summaryKeyword  = "summary"
	schemaKeyword   = "include_in_schema"
	routerArgument  = "router"
	falseLiteral    = "False"
	applicationType = "fastapi.FastAPI"
)

// Detector reads FastAPI apps and routers.
type Detector struct{}

func New() Detector { return Detector{} }

func (Detector) Name() string { return name }

func (Detector) Language() string { return "python" }

// httpMethods are the decorators of a route, by the HTTP method they declare.
func httpMethods() []string {
	return []string{
		"get", "post", "put", "patch", "delete", "options", "head", "trace",
	}
}

// appTypes are what an app or a router is created from.
func appTypes() map[string]bool {
	return map[string]bool{
		applicationType:                true,
		"fastapi.applications.FastAPI": true,
		"fastapi.APIRouter":            true,
		"fastapi.routing.APIRouter":    true,
	}
}

// EntryPoints finds the routes that an app serves, directly or through the
// routers it includes.
func (Detector) EntryPoints(input detect.Input) detect.Result {
	found := newAnalysis(input)

	found.collectNodes()
	found.collectIncludes()
	found.collectRoutes()

	for _, root := range found.roots() {
		found.walk(root, "", map[*node]bool{root: true})
	}

	slices.SortFunc(found.result.EntryPoints, compareEntryPoints)

	found.result.EntryPoints = slices.CompactFunc(
		found.result.EntryPoints,
		func(a, b model.EntryPoint) bool { return a.ID == b.ID },
	)

	return found.result
}

func compareEntryPoints(a, b model.EntryPoint) int {
	if byPath := strings.Compare(a.Path, b.Path); byPath != 0 {
		return byPath
	}

	if byMethod := strings.Compare(a.Method, b.Method); byMethod != 0 {
		return byMethod
	}

	return strings.Compare(a.Handler, b.Handler)
}

// node is an app or a router: a variable assigned from the call that
// creates it.
type node struct {
	key      resolve.Target
	app      bool
	prefix   string
	includes []include
	routes   []route
}

type include struct {
	child  *node
	prefix string
}

type route struct {
	symbol  model.Symbol
	file    string
	method  string
	path    string
	summary string
	hidden  bool
}

type analysis struct {
	input   detect.Input
	nodes   map[resolve.Target]*node
	symbols map[resolve.Target]model.Symbol
	result  detect.Result
}

func newAnalysis(input detect.Input) *analysis {
	found := &analysis{
		input:   input,
		nodes:   map[resolve.Target]*node{},
		symbols: map[resolve.Target]model.Symbol{},
		result:  detect.Result{},
	}

	for _, file := range input.Files {
		for _, symbol := range file.Symbols {
			key := resolve.Target{File: file.Path, Symbol: symbol.Qualified}
			found.symbols[key] = symbol
		}
	}

	return found
}

func (a *analysis) roots() []*node {
	var roots []*node

	for _, n := range a.nodes {
		if n.app {
			roots = append(roots, n)
		}
	}

	slices.SortFunc(roots, func(x, y *node) int {
		if byFile := strings.Compare(x.key.File, y.key.File); byFile != 0 {
			return byFile
		}

		return strings.Compare(x.key.Symbol, y.key.Symbol)
	})

	return roots
}

func (a *analysis) unresolved(file string, line int, reason string) {
	a.result.Unresolved = append(a.result.Unresolved, model.Unresolved{
		Reason:   reason,
		Location: model.Location{File: file, Line: line},
	})
}

func parent(dotted string) string {
	index := strings.LastIndex(dotted, ".")
	if index < 0 {
		return ""
	}

	return dotted[:index]
}

func qualify(scope, variable string) string {
	if scope == "" {
		return variable
	}

	return scope + "." + variable
}

// argument returns the value of the keyword argument, or of the first
// positional one when keyword is empty.
func argument(arguments []model.Argument, keyword string) (string, bool) {
	for _, candidate := range arguments {
		if candidate.Name == keyword {
			return candidate.Value, true
		}
	}

	return "", false
}

func firstLine(doc string) string {
	for line := range strings.SplitSeq(doc, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			return trimmed
		}
	}

	return ""
}
