package resolve

import (
	"fmt"
	"slices"
	"strings"

	"github.com/kasir-barati/archdescribe/internal/model"
)

type entityKind int

const (
	kindNone entityKind = iota
	kindModule
	kindSymbol
	kindConstant
	// kindLocal is a variable of a function, kept from one call.
	kindLocal
)

// entity is what a name led to. unit is nil for a package that only has
// files below it. reason is set when kind is kindNone, and external when the
// name leads outside the project, to the dotted name it is imported as.
type entity struct {
	kind     entityKind
	unit     *unit
	name     string
	reason   string
	external string
}

func noEntity(reason string) entity {
	return entity{
		kind: kindNone, unit: nil, name: "", reason: reason, external: "",
	}
}

func externalEntity(name string) entity {
	found := noEntity("imported from outside the project: " + name)
	found.external = name

	return found
}

func (r *Resolver) depthReached(name string) entity {
	return noEntity(fmt.Sprintf(
		"stopped at %s after following %d imports, aliases or base classes (resolve.depth)",
		name,
		r.depth,
	))
}

func (e entity) symbol() (model.Symbol, bool) {
	if e.kind != kindSymbol {
		return model.Symbol{}, false
	}

	symbol, found := e.unit.symbols[e.name]

	return symbol, found
}

// defined finds name directly in the file: a symbol or a constant.
func (u *unit) defined(name string) (entity, bool) {
	if _, found := u.symbols[name]; found {
		return entity{
			kind: kindSymbol, unit: u, name: name, reason: "",
		}, true
	}

	if _, found := u.constants[name]; found {
		return entity{
			kind: kindConstant, unit: u, name: name, reason: "",
		}, true
	}

	return noEntity(""), false
}

// name binds a bare name seen in unit u: defined there, imported, or
// brought in by a wildcard import.
func (r *Resolver) name(u *unit, name string, hops int) entity {
	if hops > r.depth {
		return r.depthReached(name)
	}

	if found, ok := u.defined(name); ok {
		return found
	}

	if bound, ok := u.bindings[name]; ok {
		return r.follow(bound, hops+1)
	}

	for _, module := range u.wildcards {
		imported := r.moduleNamed(module)
		if imported.unit == nil {
			continue
		}

		if found := r.name(
			imported.unit,
			name,
			hops+1,
		); found.kind != kindNone {
			return found
		}
	}

	return noEntity(fmt.Sprintf(
		"%s is not defined in %s, so it is a local variable, a parameter, a builtin or comes from outside the project",
		name,
		u.file.Path,
	))
}

func (r *Resolver) follow(bound binding, hops int) entity {
	if bound.name == "" {
		return r.moduleNamed(bound.module)
	}

	if sub := r.moduleNamed(
		dotted(bound.module, bound.name),
	); sub.kind == kindModule {
		return sub
	}

	module := r.moduleNamed(bound.module)

	switch {
	case module.external != "":
		return externalEntity(dotted(bound.module, bound.name))
	case module.kind == kindNone:
		return module
	case module.unit == nil:
		return noEntity(fmt.Sprintf(
			"%s is not in the package %s", bound.name, bound.module,
		))
	default:
		return r.name(module.unit, bound.name, hops)
	}
}

// member binds name looked up on an entity, as in module.name or Class.name.
func (r *Resolver) member(from entity, name string, hops int) entity {
	switch from.kind {
	case kindModule:
		if sub := r.moduleNamed(
			dotted(from.name, name),
		); sub.kind == kindModule {
			return sub
		}

		if from.unit == nil {
			return noEntity(fmt.Sprintf(
				"%s is not in the package %s", name, from.name,
			))
		}

		return r.name(from.unit, name, hops+1)
	case kindSymbol:
		return r.classMember(from, name, hops+1, map[string]bool{})
	case kindConstant, kindLocal:
		if typed, ok := r.constructed(from, hops); ok {
			return r.member(typed, name, hops+1)
		}

		return noEntity(fmt.Sprintf(
			"%s is an attribute of %s, a value whose type is not known",
			name,
			from.name,
		))
	case kindNone:
		if from.external != "" {
			return externalEntity(dotted(from.external, name))
		}
	}

	return from
}

// classMember looks for name on a class and then on its base classes, left
// to right. Anything that is not a class has no members to find.
func (r *Resolver) classMember(
	class entity,
	name string,
	hops int,
	seen map[string]bool,
) entity {
	symbol, ok := class.symbol()
	if !ok || symbol.Kind != model.Class {
		return noEntity(fmt.Sprintf(
			"%s is an attribute of %s, which is not a class",
			name,
			class.name,
		))
	}

	if hops > r.depth {
		return r.depthReached(class.name)
	}

	key := class.unit.file.Path + "\x00" + class.name
	if seen[key] {
		return noEntity(fmt.Sprintf("%s inherits from itself", class.name))
	}

	seen[key] = true

	if found, found2 := class.unit.defined(class.name + "." + name); found2 {
		return found
	}

	if held, ok := r.fieldOf(class, name, hops); ok {
		return held
	}

	if found := r.fromBases(
		class,
		symbol.Bases,
		name,
		hops,
		seen,
	); found.kind != kindNone ||
		found.external != "" {
		return found
	}

	return noEntity(fmt.Sprintf(
		"%s has no %s, and neither has a base class in the project",
		class.name,
		name,
	))
}

// fromBases looks for name on the base classes, left to right. A member of a
// base class from outside the project is outside the project too.
func (r *Resolver) fromBases(
	class entity,
	bases []string,
	name string,
	hops int,
	seen map[string]bool,
) entity {
	outside := noEntity("")

	for _, base := range bases {
		baseClass := r.path(class.unit, "", strings.Split(base, "."), hops+1)
		if baseClass.kind == kindNone && baseClass.external != "" {
			outside = externalEntity(dotted(baseClass.external, name))

			continue
		}

		if baseClass.kind != kindSymbol {
			continue
		}

		if found := r.classMember(
			baseClass,
			name,
			hops+1,
			seen,
		); found.kind != kindNone || found.external != "" {
			return found
		}
	}

	return outside
}

// path binds a dotted name seen inside the symbol in of unit u.
func (r *Resolver) path(
	u *unit,
	in string,
	parts []string,
	hops int,
) entity {
	current, rest := r.head(u, in, parts, hops)

	for _, part := range rest {
		if current.kind == kindNone && current.external == "" {
			return current
		}

		current = r.member(current, part, hops)
	}

	return current
}

func (r *Resolver) head(
	u *unit,
	in string,
	parts []string,
	hops int,
) (entity, []string) {
	if len(parts) > 1 && slices.Contains(r.conventions.Receivers(), parts[0]) {
		class := enclosingClass(u, in)
		if class == "" {
			return noEntity(parts[0] + " is used outside a class"), nil
		}

		return entity{
			kind: kindSymbol, unit: u, name: class, reason: "",
		}, parts[1:]
	}

	if annotation, found := parameterAnnotation(u, in, parts[0]); found {
		return r.typeOf(u, in, annotation, hops), parts[1:]
	}

	if local, found := localVariable(u, in, parts[0]); found {
		return local, parts[1:]
	}

	if local, found := localConstant(u, in, parts[0]); found {
		return local, parts[1:]
	}

	return r.name(u, parts[0], hops), parts[1:]
}

// localVariable finds a variable assigned from a call in the symbol in or in
// one around it.
func localVariable(u *unit, in, name string) (entity, bool) {
	for scope := in; scope != ""; scope = parent(scope) {
		key := dotted(scope, name)
		if _, found := u.assigned[key]; found {
			return entity{
				kind: kindLocal, unit: u, name: key, reason: "", external: "",
			}, true
		}
	}

	return noEntity(""), false
}

// constructed is the class a variable is the one instance of: it is assigned
// once, from a call to a class of the project.
func (r *Resolver) constructed(variable entity, hops int) (entity, bool) {
	calls := variable.unit.assigned[variable.name]
	if len(calls) != 1 || hops > r.depth {
		return noEntity(""), false
	}

	result := r.resultOf(r.path(
		variable.unit,
		calls[0].In,
		strings.Split(calls[0].Callee, "."),
		hops+1,
	), hops)

	if result.kind == kindSymbol || result.external != "" {
		return result, true
	}

	return noEntity(""), false
}

// enclosingClass is the innermost class around the symbol in.
func enclosingClass(u *unit, in string) string {
	for name := in; name != ""; name = parent(name) {
		if symbol, found := u.symbols[name]; found &&
			symbol.Kind == model.Class {
			return name
		}
	}

	return ""
}
