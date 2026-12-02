package c4

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/kasir-barati/archdescribe/internal/emit"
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

// named is a name that becomes an element, and where it was written.
type named struct {
	kind    string
	name    string
	service string
	at      model.Location
}

// namesOf lists what the extracted files name, in service, path and line
// order, so the spelling that comes first is the same whatever order the files
// were read in.
func namesOf(extracted model.Extracted) []named {
	var found []named

	for _, service := range extracted.Services {
		found = append(found, named{
			kind: "service", name: service.Name, service: service.Name,
		})

		for _, flow := range service.Flows {
			for _, op := range withSystem(flow.Operations) {
				found = append(found, named{
					kind:    systemKind(op.Kind),
					name:    op.System,
					service: service.Name,
					at:      op.Location,
				})
			}
		}
	}

	slices.SortStableFunc(found, func(a, b named) int {
		return cmp.Or(
			strings.Compare(a.service, b.service),
			strings.Compare(a.at.File, b.at.File),
			a.at.Line-b.at.Line,
		)
	})

	return found
}

func (n named) place() string {
	if n.at.File == "" {
		return "the service " + n.service
	}

	return fmt.Sprintf("%s:%d", n.at.File, n.at.Line)
}

// collisions lists the names that differ but become the same element id.
func collisions(extracted model.Extracted) []emit.Problem {
	first := map[string]named{}

	var problems []emit.Problem

	for _, item := range namesOf(extracted) {
		id := elementID(item.name)

		previous, seen := first[id]
		if !seen {
			first[id] = item

			continue
		}

		if normalized(previous.name) != normalized(item.name) {
			problems = append(problems, emit.Problem{
				Service: item.service,
				File:    item.at.File,
				Line:    item.at.Line,
				Message: fmt.Sprintf(
					"%q (%s) and %q (%s) get the same element id %q",
					previous.name,
					previous.place(),
					item.name,
					item.place(),
					id,
				),
			})
		}
	}

	return problems
}

func buildGraph(extracted model.Extracted) (*graph, error) {
	g := &graph{elements: map[string]element{}}
	names := map[string]string{}

	for _, item := range namesOf(extracted) {
		id := elementID(item.name)

		if previous, seen := names[id]; seen {
			if normalized(previous) != normalized(item.name) {
				return nil, fmt.Errorf(
					"%w: %q and %q become %q",
					errIDCollision, previous, item.name, id,
				)
			}

			if item.kind == "service" {
				g.elements[id] = element{
					id: id, kind: item.kind, name: g.elements[id].name,
				}
			}

			continue
		}

		names[id] = item.name
		g.elements[id] = element{
			id:   id,
			kind: item.kind,
			name: strings.Join(strings.Fields(item.name), " "),
		}
	}

	return g, nil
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
