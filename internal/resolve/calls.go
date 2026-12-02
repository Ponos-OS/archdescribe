package resolve

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/kasir-barati/archdescribe/internal/model"
)

// Call binds one call found in the file at path. A call to a method of a
// class binds to the method and to every override of it in the subclasses
// found in the project, because the receiver's class is not known. A call to
// a class binds to the class.
func (r *Resolver) Call(path string, call model.Call) Resolution {
	u, ok := r.units[path]
	if !ok {
		return unresolved("%s is not a file of this service", path)
	}

	parts := strings.Split(call.Callee, ".")
	if !plainName(parts) {
		return unresolved(
			"the callee %q is not a plain dotted name",
			call.Callee,
		)
	}

	found := r.path(u, call.In, parts, 0)

	switch found.kind {
	case kindSymbol:
		return r.callTargets(found)
	case kindModule:
		return unresolved("%s is a module, not something to call", call.Callee)
	case kindConstant, kindLocal:
		return unresolved(
			"%s is a constant, and what it holds is not known",
			call.Callee,
		)
	case kindNone:
	}

	return unresolved("%s", found.reason)
}

func unresolved(format string, args ...any) Resolution {
	return Resolution{Targets: nil, Reason: fmt.Sprintf(format, args...)}
}

func plainName(parts []string) bool {
	for _, part := range parts {
		if part == "" {
			return false
		}

		if strings.ContainsFunc(part, isExpressionChar) {
			return false
		}
	}

	return true
}

// isExpressionChar is true for what turns a dotted name into an expression:
// a call, an index, an operator, a quote or a space.
func isExpressionChar(char rune) bool {
	return unicode.IsSpace(char) ||
		strings.ContainsRune(`()[]{}<>,;:'"`+"`"+`+-*/%=!&|^~?@#\`, char)
}

func (r *Resolver) callTargets(found entity) Resolution {
	symbol, _ := found.symbol()
	own := Target{File: found.unit.file.Path, Symbol: found.name}

	if symbol.Kind != model.Method {
		return Resolution{Targets: []Target{own}, Reason: ""}
	}

	owner := Target{File: own.File, Symbol: parent(found.name)}
	targets := r.overrides(owner, symbol.Name)

	if r.abstract(found.unit, symbol) {
		if len(targets) == 0 {
			return unresolved(
				"%s is abstract and no class in the project implements it",
				found.name,
			)
		}
	} else {
		targets = append(targets, own)
	}

	slices.SortFunc(targets, func(a, b Target) int {
		return cmp.Or(
			strings.Compare(a.File, b.File),
			strings.Compare(a.Symbol, b.Symbol),
		)
	})

	return Resolution{Targets: slices.Compact(targets), Reason: ""}
}

func (r *Resolver) abstract(u *unit, method model.Symbol) bool {
	owner, found := u.symbols[parent(method.Qualified)]
	if !found {
		return false
	}

	return r.conventions.Abstract(method, owner)
}

// overrides lists the methods called name of the classes below owner.
func (r *Resolver) overrides(owner Target, name string) []Target {
	var found []Target

	classes := r.below(owner)
	if described, ok := r.units[owner.File].symbols[owner.Symbol]; ok &&
		r.conventions.Protocol(described) {
		classes = append(classes, r.implementers(owner)...)
	}

	for _, class := range classes {
		u := r.units[class.File]
		method, ok := u.symbols[class.Symbol+"."+name]

		if ok && method.Kind == model.Method {
			found = append(found, Target{
				File:   class.File,
				Symbol: method.Qualified,
			})
		}
	}

	return found
}

// below lists every class that inherits from class, directly or not.
func (r *Resolver) below(class Target) []Target {
	var all []Target

	seen := map[Target]bool{class: true}
	queue := []Target{class}

	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]

		for _, child := range r.subclasses[next] {
			if seen[child] {
				continue
			}

			seen[child] = true

			all = append(all, child)
			queue = append(queue, child)
		}
	}

	return all
}

func (r *Resolver) indexSubclasses() {
	for _, u := range r.sortedUnits() {
		for _, symbol := range u.file.Symbols {
			if symbol.Kind != model.Class {
				continue
			}

			child := Target{File: u.file.Path, Symbol: symbol.Qualified}

			for _, base := range symbol.Bases {
				r.addSubclass(u, symbol, base, child)
			}
		}
	}
}

func (r *Resolver) addSubclass(
	u *unit,
	symbol model.Symbol,
	base string,
	child Target,
) {
	parts := strings.Split(base, ".")

	found := r.path(u, parent(symbol.Qualified), parts, 0)
	if resolved, ok := found.symbol(); !ok || resolved.Kind != model.Class {
		return
	}

	key := Target{File: found.unit.file.Path, Symbol: found.name}
	r.subclasses[key] = append(r.subclasses[key], child)
}

// implementers lists the classes that have every method of a protocol, which
// is all it takes to implement one.
func (r *Resolver) implementers(protocol Target) []Target {
	methods := r.methodsOf(r.units[protocol.File], protocol.Symbol)
	if len(methods) == 0 {
		return nil
	}

	var found []Target

	for _, u := range r.sortedUnits() {
		for _, symbol := range u.file.Symbols {
			if symbol.Kind != model.Class || r.conventions.Protocol(symbol) {
				continue
			}

			if containsAll(r.methodsOf(u, symbol.Qualified), methods) {
				found = append(found, Target{
					File:   u.file.Path,
					Symbol: symbol.Qualified,
				})
			}
		}
	}

	return found
}

// methodsOf are the names of the methods a class defines itself.
func (*Resolver) methodsOf(u *unit, class string) []string {
	var names []string

	for _, symbol := range u.file.Symbols {
		if symbol.Kind == model.Method && parent(symbol.Qualified) == class {
			names = append(names, symbol.Name)
		}
	}

	return names
}

func containsAll(have, want []string) bool {
	for _, name := range want {
		if !slices.Contains(have, name) {
			return false
		}
	}

	return true
}
