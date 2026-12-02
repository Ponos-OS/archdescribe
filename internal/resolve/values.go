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
