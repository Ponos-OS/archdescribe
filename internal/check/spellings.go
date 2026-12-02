package check

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/kasir-barati/archdescribe/internal/model"
)

type spelling struct {
	text    string
	service string
	at      model.Location
}

// spellings warns about a system written in more than one way. The names are
// the same system whatever their case or spacing, and the first spelling in
// service, path and line order is the one the outputs show.
func spellings(services []model.Service) []Finding {
	written, order := writtenSystems(services)

	var found []Finding

	for _, key := range order {
		if finding, differ := differing(written[key]); differ {
			found = append(found, finding)
		}
	}

	return found
}

// writtenSystems lists every place each system is written, by normalized
// name, and the names in the order they were met.
func writtenSystems(
	services []model.Service,
) (map[string][]spelling, []string) {
	written := map[string][]spelling{}

	var order []string

	for _, service := range services {
		for _, flow := range service.Flows {
			for _, operation := range flow.Operations {
				if operation.System == "" {
					continue
				}

				key := normalized(operation.System)
				if _, seen := written[key]; !seen {
					order = append(order, key)
				}

				written[key] = append(written[key], spelling{
					text:    operation.System,
					service: service.Name,
					at:      operation.Location,
				})
			}
		}
	}

	return written, order
}

func differing(all []spelling) (Finding, bool) {
	ordered := slices.Clone(all)

	slices.SortStableFunc(ordered, func(a, b spelling) int {
		return cmp.Or(
			strings.Compare(a.service, b.service),
			strings.Compare(a.at.File, b.at.File),
			a.at.Line-b.at.Line,
		)
	})

	first := ordered[0]

	var others []string

	for _, other := range ordered[1:] {
		place := fmt.Sprintf(
			"%q (%s:%d)",
			other.text,
			other.at.File,
			other.at.Line,
		)
		if other.text != first.text && !slices.Contains(others, place) {
			others = append(others, place)
		}
	}

	if len(others) == 0 {
		return Finding{}, false
	}

	return Finding{
		Service: first.service,
		File:    first.at.File,
		Line:    first.at.Line,
		Message: fmt.Sprintf(
			"the system %q is also written %s; unify the spelling",
			first.text, strings.Join(others, ", "),
		),
	}, true
}
