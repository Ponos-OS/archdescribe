package resolve

import "strings"

// ReferenceKind says what a name leads to.
type ReferenceKind int

const (
	// Unknown is a name that leads nowhere known; Reason says why.
	Unknown ReferenceKind = iota
	// ProjectSymbol is a class, function or method of the project.
	ProjectSymbol
	// ProjectVariable is a name assigned in the project, at module level or
	// in a class body.
	ProjectVariable
	// External is something imported from outside the project; External
	// holds its dotted name as imported, such as fastapi.APIRouter.
	External
)

// Reference is what a name written in a file leads to.
type Reference struct {
	Kind     ReferenceKind
	Target   Target
	External string
	Reason   string
}

// Reference follows a dotted name, as written inside the symbol in of the
// file at path, to what it names. It does not read values: use Value for
// that.
func (r *Resolver) Reference(path, in, expr string) Reference {
	u, ok := r.units[path]
	if !ok {
		return Reference{Reason: path + " is not a file of this service"}
	}

	parts := strings.Split(strings.TrimSpace(expr), ".")
	if !plainName(parts) {
		return Reference{Reason: expr + " is not a plain dotted name"}
	}

	found := r.path(u, in, parts, 0)

	switch found.kind {
	case kindSymbol:
		return Reference{
			Kind:   ProjectSymbol,
			Target: Target{File: found.unit.file.Path, Symbol: found.name},
		}
	case kindConstant, kindLocal:
		return Reference{
			Kind:   ProjectVariable,
			Target: Target{File: found.unit.file.Path, Symbol: found.name},
		}
	case kindModule:
		return Reference{Reason: expr + " is a module"}
	case kindNone:
		if found.external != "" {
			return Reference{
				Kind:     External,
				External: found.external,
				Reason:   found.reason,
			}
		}
	}

	return Reference{Reason: found.reason}
}

// Names are the dotted names a rule can use for a project symbol: each name
// an import can use for its file, then the symbol.
func (r *Resolver) Names(target Target) []string {
	u, ok := r.units[target.File]
	if !ok {
		return nil
	}

	names := make([]string, len(u.names))
	for i, module := range u.names {
		names[i] = dotted(module, target.Symbol)
	}

	return names
}
