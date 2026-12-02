package archdescribe

import (
	"errors"
	"fmt"
	"io"

	"github.com/kasir-barati/archdescribe/internal/flow"
	"github.com/kasir-barati/archdescribe/internal/model"
)

var errNoEntryPoint = errors.New("no entry point has the id")

// Explain writes the flow of an entry point, from the extracted files: the
// calls the walk entered, each operation with the comment it came from and
// where it leads, and what could not be resolved.
func (t Tool) Explain(configPath, entryPoint string, out io.Writer) error {
	cfg, err := t.load(configPath)
	if err != nil {
		return err
	}

	extracted, err := model.Read(cfg.ExtractionDir, Version)
	if err != nil {
		return err
	}

	flow.Link(extracted.Services)

	found := false

	for _, service := range extracted.Services {
		for _, one := range service.Flows {
			if one.EntryPoint != entryPoint {
				continue
			}

			found = true

			if err := explain(out, service, one); err != nil {
				return fmt.Errorf("writing the flow: %w", err)
			}
		}
	}

	if !found {
		return fmt.Errorf("%w %q", errNoEntryPoint, entryPoint)
	}

	return nil
}

const callIndent = 2

// printer writes lines and keeps the first error.
type printer struct {
	out io.Writer
	err error
}

func (p *printer) printf(format string, args ...any) {
	if p.err != nil {
		return
	}

	_, p.err = fmt.Fprintf(p.out, format, args...)
}

func explain(out io.Writer, service model.Service, one model.Flow) error {
	p := &printer{out: out, err: nil}

	p.printf("%s: %s\ncalls entered:\n", service.Name, one.EntryPoint)

	for _, call := range one.Calls {
		p.printf(
			"  %*s%s  %s:%d  -> %s\n",
			(call.Depth-1)*callIndent, "", call.Callee,
			call.Location.File, call.Location.Line, call.Target,
		)
	}

	p.printf("operations:\n")

	for index, operation := range one.Operations {
		p.printf("  %d. %s", index+1, describe(operation))
	}

	p.printf("unresolved:\n")

	for _, unresolved := range one.Unresolved {
		p.printf(
			"  %s:%d  %s\n",
			unresolved.Location.File,
			unresolved.Location.Line,
			unresolved.Reason,
		)
	}

	return p.err
}

func describe(operation model.Operation) string {
	line := fmt.Sprintf(
		"%s %s via %s", operation.Kind, operation.Target, operation.System,
	)

	if operation.When != "" {
		line += " when " + operation.When
	}

	line += fmt.Sprintf(
		"  (comment at %s:%d)",
		operation.Location.File, operation.Location.Line,
	)

	if operation.Link != nil {
		line += fmt.Sprintf(
			"  -> %s: %s", operation.Link.Service, operation.Link.EntryPoint,
		)
	}

	return line + "\n"
}
