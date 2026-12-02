// Package check finds what is wrong with the architecture the flows describe:
// calls into watched packages nobody commented, queues and routes with no
// partner, systems written in more than one way, and calls that could not be
// resolved. It reads the flows and nothing else.
package check

import (
	"fmt"

	"github.com/kasir-barati/archdescribe/internal/model"
)

// Finding is one thing to fix, at a place in the source of a service.
type Finding struct {
	Service string
	File    string
	Line    int
	Message string
}

// Result is what Run found: Errors fail the check, Warnings do not.
type Result struct {
	Errors   []Finding
	Warnings []Finding
}

// Input is the services as extract wrote them.
type Input struct {
	Services []model.Service
	// UnresolvedIsError makes the calls that could not be resolved errors
	// instead of warnings.
	UnresolvedIsError bool
}

// Run checks the flows of every service.
func Run(input Input) Result {
	var result Result

	result.Errors = append(result.Errors, watched(input.Services)...)
	result.Errors = append(result.Errors, partners(input.Services)...)

	found := unresolved(input.Services)
	if input.UnresolvedIsError {
		result.Errors = append(result.Errors, found...)
	} else {
		result.Warnings = append(result.Warnings, found...)
	}

	result.Warnings = append(result.Warnings, spellings(input.Services)...)

	return result
}

func watched(services []model.Service) []Finding {
	var found []Finding

	for _, service := range services {
		for _, flow := range service.Flows {
			for _, call := range flow.Watched {
				found = append(found, Finding{
					Service: service.Name,
					File:    call.Location.File,
					Line:    call.Location.Line,
					Message: fmt.Sprintf(
						"%s calls into %s, which is watched, and no does or ignore comment covers it (flow %s)",
						call.Callee,
						call.Package,
						flow.EntryPoint,
					),
				})
			}
		}
	}

	return found
}

func unresolved(services []model.Service) []Finding {
	var found []Finding

	for _, service := range services {
		for _, flow := range service.Flows {
			for _, call := range flow.Unresolved {
				found = append(found, Finding{
					Service: service.Name,
					File:    call.Location.File,
					Line:    call.Location.Line,
					Message: fmt.Sprintf(
						"%s (flow %s)",
						call.Reason,
						flow.EntryPoint,
					),
				})
			}
		}
	}

	return found
}
