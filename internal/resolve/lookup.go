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
)

// entity is what a name led to. unit is nil for a package that only has
// files below it. reason is set when kind is kindNone.
type entity struct {
	kind   entityKind
	unit   *unit
	name   string
	reason string
}

func noEntity(reason string) entity {
	return entity{kind: kindNone, unit: nil, name: "", reason: reason}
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
	case kindConstant:
		return noEntity(fmt.Sprintf(
			"%s is an attribute of %s, a value whose type is not known",
			name,
			from.name,
		))
	case kindNone:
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

	for _, base := range symbol.Bases {
		baseClass := r.path(class.unit, "", strings.Split(base, "."), hops+1)
		if baseClass.kind != kindSymbol {
			continue
		}

		if found := r.classMember(
			baseClass,
			name,
			hops+1,
			seen,
		); found.kind != kindNone {
			return found
		}
	}

	return noEntity(fmt.Sprintf(
		"%s has no %s, and neither has a base class in the project",
		class.name,
		name,
	))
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
		if current.kind == kindNone {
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

	return r.name(u, parts[0], hops), parts[1:]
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
