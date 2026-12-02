package resolve

import (
	"slices"
	"strings"

	"github.com/kasir-barati/archdescribe/internal/model"
)

// ReferenceKind says what a name leads to.
type ReferenceKind int

const (
	// Unknown is a name that leads nowhere known; Reason says why.
	Unknown ReferenceKind = iota
	// ProjectSymbol is a class, function or method of the project.
	ProjectSymbol
	// ProjectVariable is a name assigned in the project, at module level, in
	// a class body or in a function.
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

// Parameters are the names of the parameters of a function or method of the
// project, without the receiver of a method.
func (r *Resolver) Parameters(target Target) []string {
	u, ok := r.units[target.File]
	if !ok {
		return nil
	}

	symbol, found := u.symbols[target.Symbol]
	if !found {
		return nil
	}

	receivers := r.conventions.Receivers()
	names := make([]string, 0, len(symbol.Parameters))

	for index, parameter := range symbol.Parameters {
		if index == 0 && symbol.Kind == model.Method &&
			slices.Contains(receivers, parameter.Name) {
			continue
		}

		names = append(names, parameter.Name)
	}

	return names
}

// IsParameter says whether name is a parameter of the function in or of one
// around it.
func (r *Resolver) IsParameter(path, in, name string) bool {
	u, ok := r.units[path]
	if !ok {
		return false
	}

	_, found := parameterAnnotation(u, in, name)

	return found
}

// IsReceiver says whether name is what a method calls the object it runs on.
func (r *Resolver) IsReceiver(name string) bool {
	return slices.Contains(r.conventions.Receivers(), name)
}
