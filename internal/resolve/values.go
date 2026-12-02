package resolve

import (
	"fmt"
	"strings"

	"github.com/kasir-barati/archdescribe/internal/model"
)

// Value follows the text of an argument, as written in the symbol in of the
// file at path, to a literal: the literal itself, or a module constant or
// class attribute assigned one, directly or through other constants.
func (r *Resolver) Value(path, in, expr string) Value {
	u, ok := r.units[path]
	if !ok {
		return notValue("%s is not a file of this service", path)
	}

	expr = strings.TrimSpace(expr)

	if text, literal := r.conventions.Literal(expr); literal {
		return Value{Text: text, Reason: ""}
	}

	parts := strings.Split(expr, ".")
	if !plainName(parts) {
		return notValue("%s is not a literal or a name", expr)
	}

	return r.constant(r.path(u, in, parts, 0), expr, 0)
}

func notValue(format string, args ...any) Value {
	return Value{Text: "", Reason: fmt.Sprintf(format, args...)}
}

func (r *Resolver) constant(found entity, expr string, hops int) Value {
	switch found.kind {
	case kindConstant:
	case kindNone:
		return notValue("%s", found.reason)
	case kindModule, kindSymbol:
		return notValue("%s is not a constant", expr)
	case kindLocal:
		return notValue(
			"%s is a variable of a function, whose value is not known", expr,
		)
	}

	definitions := found.unit.constants[found.name]
	if len(definitions) > 1 {
		return notValue("%s is assigned more than once", found.name)
	}

	definition := definitions[0]

	switch definition.Kind {
	case model.StringValue, model.NumberValue:
		return Value{Text: definition.Value, Reason: ""}
	case model.NameValue:
		return r.followName(found, definition, hops)
	case model.ExpressionValue:
	}

	return notValue(
		"%s is assigned %s, which is computed or read at run time, not a literal",
		found.name,
		definition.Value,
	)
}

func (r *Resolver) followName(
	found entity,
	definition model.Constant,
	hops int,
) Value {
	if hops >= r.depth {
		return notValue(
			"stopped at %s after following %d constants (resolve.depth)",
			definition.Value,
			r.depth,
		)
	}

	inClass := enclosingClass(found.unit, parent(found.name))
	next := r.path(
		found.unit,
		inClass,
		strings.Split(definition.Value, "."),
		hops+1,
	)

	return r.constant(next, definition.Value, hops+1)
}

// Text is the text an expression stands for: what Value gives, or, for a
// string written with values inside it, the text with each value kept
// between braces and the ones that are constants filled in. Reason says why
// Text is empty.
func (r *Resolver) Text(path, in, expr string) Value {
	if value := r.Value(path, in, expr); value.Resolved() {
		return value
	}

	if pattern, ok := r.conventions.Pattern(strings.TrimSpace(expr)); ok {
		return Value{Text: r.fill(path, in, pattern), Reason: ""}
	}

	return r.namedPattern(path, in, expr)
}

// namedPattern reads a variable that is assigned a string with values inside
// it: key = f"userinfo:{user}".
func (r *Resolver) namedPattern(path, in, expr string) Value {
	u, ok := r.units[path]
	parts := strings.Split(strings.TrimSpace(expr), ".")

	if !ok || !plainName(parts) {
		return r.Value(path, in, expr)
	}

	found := r.path(u, in, parts, 0)
	if found.kind != kindConstant ||
		len(found.unit.constants[found.name]) != 1 {
		return r.Value(path, in, expr)
	}

	definition := found.unit.constants[found.name][0]

	pattern, isPattern := r.conventions.Pattern(definition.Value)
	if !isPattern {
		return r.Value(path, in, expr)
	}

	return Value{
		Text: r.fill(found.unit.file.Path, parent(found.name), pattern),
	}
}

// fill replaces the {name} of a pattern by the literal the name is a
// constant for, and leaves the others.
func (r *Resolver) fill(path, in, pattern string) string {
	var out strings.Builder

	for {
		open := strings.IndexByte(pattern, '{')

		closing := strings.IndexByte(pattern, '}')
		if open < 0 || closing < open {
			out.WriteString(pattern)

			return out.String()
		}

		field := pattern[open+1 : closing]
		out.WriteString(pattern[:open])

		if value := r.Value(path, in, field); value.Resolved() {
			out.WriteString(value.Text)
		} else {
			out.WriteString("{" + field + "}")
		}

		pattern = pattern[closing+1:]
	}
}
