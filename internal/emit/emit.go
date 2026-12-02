// Package emit defines what an output format is. A format reads the extracted
// files and nothing else, so a new one never touches detection.
package emit

import (
	"slices"

	"github.com/kasir-barati/archdescribe/internal/model"
)

// OptionError is one option a format does not accept.
type OptionError struct {
	Key     string
	Message string
}

// Problem is something in the extracted files that this format cannot write,
// at a place in the source of a service (File is empty for a service).
type Problem struct {
	Service string
	File    string
	Line    int
	Message string
}

// Writer turns the extracted files into the files of one output.
type Writer interface {
	Write(extracted model.Extracted, dir string) error
	// Check lists what Write would refuse, each with its place, writing
	// nothing.
	Check(extracted model.Extracted) []Problem
}

// Emitter is one output format.
type Emitter interface {
	Format() string
	// Prepare validates the options of an output and binds them into a Writer.
	Prepare(options map[string]any) (Writer, []OptionError)
}

// Registry holds the formats in effect.
type Registry struct {
	emitters map[string]Emitter
}

func NewRegistry(emitters ...Emitter) Registry {
	registry := Registry{emitters: map[string]Emitter{}}
	for _, emitter := range emitters {
		registry.emitters[emitter.Format()] = emitter
	}

	return registry
}

func (r Registry) Lookup(format string) (Emitter, bool) {
	emitter, ok := r.emitters[format]

	return emitter, ok
}

func (r Registry) Formats() []string {
	formats := make([]string, 0, len(r.emitters))
	for format := range r.emitters {
		formats = append(formats, format)
	}

	slices.Sort(formats)

	return formats
}
