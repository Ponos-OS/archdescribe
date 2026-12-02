// Package c4 writes the LikeC4 project: a specification, the model and one
// dynamic view per entry point.
package c4

import (
	"github.com/kasir-barati/archdescribe/internal/emit"
	"github.com/kasir-barati/archdescribe/internal/model"
)

const format = "c4"

type Emitter struct{}

func (Emitter) Format() string { return format }

func (Emitter) Prepare(raw map[string]any) (emit.Writer, []emit.OptionError) {
	options, problems := parseOptions(raw)
	if len(problems) > 0 {
		return nil, problems
	}

	return writer{options: options}, nil
}

type writer struct {
	options Options
}

func (w writer) Write(extracted model.Extracted, dir string) error {
	return write(w.options, extracted, dir)
}

func (writer) Check(extracted model.Extracted) []emit.Problem {
	return collisions(extracted)
}
