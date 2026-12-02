package c4

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/kasir-barati/archdescribe/internal/model"
)

type element struct {
	id   string
	kind string
	name string
}

type graph struct {
	elements map[string]element
}

// elementID is the identifier of a name in the model. Names that differ only
// in case, spacing or punctuation are the same system.
func elementID(name string) string {
	var id strings.Builder

	lastUnderscore := true

	for _, r := range strings.ToLower(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			id.WriteRune(r)

			lastUnderscore = false

			continue
		}

		if !lastUnderscore {
			id.WriteByte('_')

			lastUnderscore = true
		}
	}

	return strings.Trim(id.String(), "_")
}

func normalized(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}

func systemKind(kind model.OperationKind) string {
	switch {
	case strings.HasPrefix(string(kind), "db."):
		return "database"
	case strings.HasPrefix(string(kind), "cache."):
		return "cache"
	case strings.HasPrefix(string(kind), "broker."):
		return "broker"
	default:
		return "external"
	}
}

// withSystem keeps the operations whose system is known: an operation that
// is not yet tied to one has no element to draw.
func withSystem(operations []model.Operation) []model.Operation {
	known := make([]model.Operation, 0, len(operations))

	for _, op := range operations {
		if op.System != "" {
			known = append(known, op)
		}
	}

	return known
}

func buildGraph(extracted model.Extracted) (*graph, error) {
	g := &graph{elements: map[string]element{}}
	names := map[string]string{}

	add := func(kind, name string) error {
		id := elementID(name)
		if previous, seen := names[id]; seen &&
			normalized(previous) != normalized(name) {
			return fmt.Errorf(
				"%w: %q and %q become %q",
				errIDCollision, previous, name, id,
			)
		}

		if _, seen := names[id]; !seen {
			names[id] = name
		}

		if _, seen := g.elements[id]; !seen {
			g.elements[id] = element{
				id:   id,
				kind: kind,
				name: strings.Join(strings.Fields(name), " "),
			}
		}

		return nil
	}

	for _, service := range extracted.Services {
		if err := add("service", service.Name); err != nil {
			return nil, err
		}

		if err := addSystems(add, service); err != nil {
			return nil, err
		}
	}

	return g, nil
}

func addSystems(
	add func(kind, name string) error,
	service model.Service,
) error {
	for _, flow := range service.Flows {
		for _, op := range withSystem(flow.Operations) {
			if err := add(systemKind(op.Kind), op.System); err != nil {
				return err
			}
		}
	}

	return nil
}

func (g *graph) sorted() []element {
	elements := make([]element, 0, len(g.elements))
	for _, e := range g.elements {
		elements = append(elements, e)
	}

	slices.SortFunc(elements, func(a, b element) int {
		return strings.Compare(a.id, b.id)
	})

	return elements
}
