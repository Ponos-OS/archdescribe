// Package detect finds entry points and operations in the facts extract read.
// A detector knows one framework or library; configuration rules cover the
// wrappers no detector knows about. Detectors are values the caller builds,
// nothing registers itself.
package detect

import (
	"slices"
	"strings"

	"github.com/kasir-barati/archdescribe/internal/model"
	"github.com/kasir-barati/archdescribe/internal/resolve"
)

// Input is one service: its files and a resolver built from them.
type Input struct {
	Service  string
	Files    []model.SourceFile
	Resolver *resolve.Resolver
}

// Result is what detection found. Unresolved lists what could not be
// decided, each with its reason.
type Result struct {
	EntryPoints []model.EntryPoint
	Operations  []model.Operation
	Unresolved  []model.Unresolved
}

// Add appends what other holds.
func (r *Result) Add(other Result) {
	r.EntryPoints = append(r.EntryPoints, other.EntryPoints...)
	r.Operations = append(r.Operations, other.Operations...)
	r.Unresolved = append(r.Unresolved, other.Unresolved...)
}

// Detector recognizes the entry points of one framework.
type Detector interface {
	// Name is how configuration and the detectors command refer to it.
	Name() string
	// Language is the language of the services it applies to.
	Language() string
	EntryPoints(input Input) Result
}

// Registry holds the built-in detectors. It is built in main and passed
// down.
type Registry struct {
	detectors []Detector
}

func NewRegistry(detectors ...Detector) Registry {
	sorted := slices.Clone(detectors)
	slices.SortFunc(sorted, func(a, b Detector) int {
		if a.Language() != b.Language() {
			return strings.Compare(a.Language(), b.Language())
		}

		return strings.Compare(a.Name(), b.Name())
	})

	return Registry{detectors: sorted}
}

// All lists every detector, by language and then name.
func (r Registry) All() []Detector {
	return slices.Clone(r.detectors)
}

// Names lists the name of every detector, sorted.
func (r Registry) Names() []string {
	names := make([]string, len(r.detectors))
	for i, detector := range r.detectors {
		names[i] = detector.Name()
	}

	slices.Sort(names)

	return names
}

// For lists the detectors of a language that are not switched off.
func (r Registry) For(language string, disabled []string) []Detector {
	var found []Detector

	for _, detector := range r.detectors {
		if detector.Language() == language &&
			!slices.Contains(disabled, detector.Name()) {
			found = append(found, detector)
		}
	}

	return found
}
