package resolve

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/kasir-barati/archdescribe/internal/model"
)

// parameterAnnotation finds the parameter called name of the function in, or
// of a function around it, with the type it is declared with.
func parameterAnnotation(u *unit, in, name string) (string, bool) {
	for scope := in; scope != ""; scope = parent(scope) {
		symbol, found := u.symbols[scope]
		if !found || symbol.Kind == model.Class {
			continue
		}

		for _, parameter := range symbol.Parameters {
			if parameter.Name == name {
				return parameter.Annotation, true
			}
		}
	}

	return "", false
}

// localConstant finds a variable of the function in, or of one around it,
// that is assigned a plain value.
func localConstant(u *unit, in, name string) (entity, bool) {
	for scope := in; scope != ""; scope = parent(scope) {
		key := dotted(scope, name)
		if _, found := u.constants[key]; found {
			return entity{
				kind:     kindConstant,
				unit:     u,
				name:     key,
				reason:   "",
				external: "",
			}, true
		}
	}

	return noEntity(""), false
}

// typeOf is what a type annotation written inside the symbol scope names.
func (r *Resolver) typeOf(
	u *unit,
	scope, annotation string,
	hops int,
) entity {
	return r.alias(
		r.named(u, scope, r.conventions.TypeName(annotation), hops),
		hops,
	)
}

// alias follows a name that is assigned a type, such as
// Deps = Annotated[Services, Depends(get_services)], to the type it stands for.
func (r *Resolver) alias(found entity, hops int) entity {
	if found.kind != kindConstant || hops > r.depth {
		return found
	}

	definitions := found.unit.constants[found.name]
	if len(definitions) != 1 || definitions[0].Kind == model.StringValue ||
		definitions[0].Kind == model.NumberValue {
		return found
	}

	target := r.typeOf(
		found.unit, parent(found.name), definitions[0].Value, hops+1,
	)
	if target.kind == kindNone && target.external == "" {
		return found
	}

	return target
}

func (r *Resolver) named(u *unit, scope, name string, hops int) entity {
	if name == "" {
		return noEntity("no type is declared")
	}

	return r.path(u, scope, strings.Split(name, "."), hops+1)
}

// fieldOf finds a field of a class by its name and gives the type it holds.
func (r *Resolver) fieldOf(class entity, name string, hops int) (entity, bool) {
	attributes := class.unit.fields[dotted(class.name, name)]
	if len(attributes) == 0 {
		return noEntity(""), false
	}

	chosen := attributes[0]

	for _, attribute := range attributes {
		if attribute.Annotation != "" {
			chosen = attribute

			break
		}
	}

	return r.fieldType(class.unit, chosen, hops), true
}

func (r *Resolver) fieldType(
	u *unit,
	attribute model.Attribute,
	hops int,
) entity {
	if hops > r.depth {
		return r.depthReached(attribute.Name)
	}

	if attribute.Annotation != "" {
		return r.typeOf(u, attribute.In, attribute.Annotation, hops)
	}

	return r.valueType(u, attribute.In, attribute.Value, hops)
}

// valueType is the type of the value an attribute is assigned: a parameter
// of the method, a name, or what a call gives.
func (r *Resolver) valueType(
	u *unit,
	scope, value string,
	hops int,
) entity {
	value = strings.TrimSpace(value)

	if callee, ok := r.conventions.Callee(value); ok {
		return r.resultOf(
			r.path(u, scope, strings.Split(callee, "."), hops+1),
			hops,
		)
	}

	parts := strings.Split(value, ".")
	if !plainName(parts) {
		return noEntity("the value is not a name or a call")
	}

	if annotation, found := parameterAnnotation(u, scope, parts[0]); found &&
		len(parts) == 1 {
		if annotation == "" {
			return r.givenAtConstruction(u, scope, parts[0], hops)
		}

		return r.typeOf(u, scope, annotation, hops)
	}

	found := r.path(u, scope, parts, hops+1)
	if typed, ok := r.constructed(found, hops); ok {
		return typed
	}

	return found
}

// resultOf is what calling the entity gives: an instance of a class of the
// project, what a function of the project is declared to return, or
// something of a library, written with () after the name of a function, which
// is not a class.
func (r *Resolver) resultOf(callee entity, hops int) entity {
	symbol, isSymbol := callee.symbol()

	switch {
	case isSymbol && symbol.Kind == model.Class:
		return callee
	case isSymbol && symbol.Returns != "":
		return r.named(
			callee.unit,
			parent(callee.name),
			r.conventions.Result(symbol.Returns),
			hops,
		)
	case callee.external == "":
		return noEntity("what the call gives is not known")
	}

	last := callee.external[strings.LastIndex(callee.external, ".")+1:]
	if first, _ := utf8.DecodeRuneInString(last); unicode.IsUpper(first) {
		return externalEntity(callee.external)
	}

	return externalEntity(callee.external + "()")
}

// site is a call to a class, where an instance of it is made.
type construction struct {
	unit *unit
	call model.Call
}

func (r *Resolver) indexConstructions() {
	r.constructions = map[Target][]construction{}

	for _, u := range r.sortedUnits() {
		for _, call := range u.file.Calls {
			found := r.path(u, call.In, strings.Split(call.Callee, "."), 0)
			if symbol, ok := found.symbol(); ok && symbol.Kind == model.Class {
				key := Target{File: found.unit.file.Path, Symbol: found.name}
				r.constructions[key] = append(
					r.constructions[key],
					construction{unit: u, call: call},
				)
			}
		}
	}
}

// givenAtConstruction is the type of a parameter of a constructor that
// declares none: what the code that makes an instance gives it, when every
// place agrees.
func (r *Resolver) givenAtConstruction(
	u *unit,
	scope, name string,
	hops int,
) entity {
	method, found := u.symbols[scope]
	if !found || method.Name != r.conventions.Constructor() {
		return noEntity("no type is declared for " + name)
	}

	class := Target{File: u.file.Path, Symbol: parent(scope)}
	parameters := r.Parameters(Target{File: u.file.Path, Symbol: scope})

	var agreed []entity

	for _, site := range r.constructions[class] {
		expr, given := argumentFor(site.call, parameters, name)
		if !given {
			continue
		}

		typed := r.valueType(site.unit, site.call.In, expr, hops+1)
		if !known(typed) {
			return noEntity(
				"the value given for " + name + " has no known type",
			)
		}

		agreed = append(agreed, typed)
	}

	switch {
	case len(agreed) == 0:
		return noEntity("no value is given for " + name)
	case slices.ContainsFunc(agreed, func(other entity) bool {
		return !sameType(agreed[0], other)
	}):
		return noEntity(name + " is given values of different types")
	default:
		return agreed[0]
	}
}

// known says whether an entity is a class of the project or something of a
// library.
func known(found entity) bool {
	return found.kind != kindNone || found.external != ""
}

func argumentFor(
	call model.Call,
	parameters []string,
	name string,
) (string, bool) {
	position := slices.Index(parameters, name)
	count := 0

	for _, argument := range call.Arguments {
		switch argument.Name {
		case name:
			return argument.Value, true
		case "":
			if count == position {
				return argument.Value, true
			}

			count++
		}
	}

	return "", false
}

func sameType(a, b entity) bool {
	if a.external != "" || b.external != "" {
		return a.external == b.external
	}

	return a.unit == b.unit && a.name == b.name
}
