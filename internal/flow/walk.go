package flow

import (
	"fmt"
	"slices"
	"strings"

	"github.com/kasir-barati/archdescribe/internal/model"
	"github.com/kasir-barati/archdescribe/internal/resolve"
)

// values are what the parameters of the function being walked stand for, and
// why the ones that stand for nothing known do not.
type values struct {
	text map[string]string
	why  map[string]string
	// at is the call that gave them.
	at model.Location
}

func noValues() values {
	return values{text: map[string]string{}, why: map[string]string{}}
}

type walker struct {
	*builder
	flow      model.Flow
	onPath    map[resolve.Target]bool
	reported  map[string]bool
	cuts      int
	truncated bool
	// covered is true while the body of a function a comment declares is
	// walked: what that body calls outside the project is what the comment
	// says, so none of it is reported.
	covered bool
}

func (b *builder) walk(entry model.EntryPoint) model.Flow {
	w := &walker{
		builder: b,
		flow: model.Flow{
			EntryPoint: entry.ID,
			Calls:      []model.FlowCall{},
			Operations: []model.Operation{},
			Unresolved: []model.Unresolved{},
			Watched:    []model.Watched{},
		},
		onPath:   map[resolve.Target]bool{},
		reported: map[string]bool{},
	}

	handler := resolve.Target{File: entry.Location.File, Symbol: entry.Handler}
	w.enter(handler, noValues(), nil, 0)

	return w.flow
}

// enter walks the body of a function. For a function that a comment declares
// as a whole, what the comment says comes first, and the body is still
// followed into the project's own functions.
func (w *walker) enter(
	target resolve.Target,
	scope values,
	when []string,
	depth int,
) {
	if w.ignored[target] {
		return
	}

	operations, wrapper := w.wrappers[target]
	for _, operation := range operations {
		w.place(operation, target, scope, when)
	}

	previous := w.covered
	w.covered = wrapper

	defer func() { w.covered = previous }()

	w.onPath[target] = true
	defer delete(w.onPath, target)

	for _, e := range w.events[target] {
		if w.truncated {
			return
		}

		here := append(slices.Clone(when), w.conditions(target, e.line)...)

		if e.operation != nil {
			w.place(*e.operation, target, scope, here)

			continue
		}

		w.call(target, *e.call, scope, here, depth)
	}
}

func (w *walker) call(
	from resolve.Target,
	call model.Call,
	scope values,
	when []string,
	depth int,
) {
	resolution := w.resolver.Call(from.File, call)
	if !resolution.Resolved() {
		w.unresolved(from.File, call, resolution.Reason)

		return
	}

	for _, target := range resolution.Targets {
		w.descend(from, call, target, scope, when, depth)
	}
}

func (w *walker) descend(
	from resolve.Target,
	call model.Call,
	target resolve.Target,
	scope values,
	when []string,
	depth int,
) {
	if w.onPath[target] {
		w.cuts++

		return
	}

	if w.dry[target] || w.classes[target] {
		return
	}

	at := model.Location{File: from.File, Line: call.Line}

	if depth+1 > w.depth {
		w.cuts++
		w.report(call.Callee, fmt.Sprintf(
			"the walk stopped before %s: it is more than %d calls deep",
			call.Callee, w.depth,
		), at)

		return
	}

	w.flow.Calls = append(w.flow.Calls, model.FlowCall{
		Callee:   call.Callee,
		Target:   target.File + ":" + target.Symbol,
		Depth:    depth + 1,
		Location: at,
	})

	operations, cuts := len(w.flow.Operations), w.cuts
	w.enter(target, w.bind(from, call, target, scope), when, depth+1)

	if len(w.flow.Operations) == operations && w.cuts == cuts {
		w.dry[target] = true
	}
}

func (w *walker) unresolved(file string, call model.Call, reason string) {
	if w.covered {
		return
	}

	at := model.Location{File: file, Line: call.Line}

	reference := w.resolver.Reference(file, call.In, call.Callee)
	if reference.Kind == resolve.External {
		w.outside(call.Callee, reference.External, at)

		return
	}

	if w.worthReporting(file, call.In, call.Callee) {
		w.report(call.Callee, reason, at)
	}
}

// worthReporting is true for a call that goes through something of the
// project or whose receiver has no known type; a builtin or a name from
// nowhere is not a call the project can be asked to explain.
func (w *walker) worthReporting(file, in, callee string) bool {
	head, _, _ := strings.Cut(callee, ".")

	if w.resolver.IsReceiver(head) {
		return true
	}

	switch w.resolver.Reference(file, in, head).Kind {
	case resolve.ProjectSymbol, resolve.ProjectVariable:
		return true
	case resolve.Unknown, resolve.External:
		return false
	}

	return false
}

// outside notes a call into a watched package that no comment covers.
func (w *walker) outside(callee, name string, at model.Location) {
	for _, watched := range w.watch {
		if name != watched && !strings.HasPrefix(name, watched+".") {
			continue
		}

		key := fmt.Sprintf("%s:%d:%s", at.File, at.Line, callee)
		if w.reported[key] {
			return
		}

		w.reported[key] = true
		w.flow.Watched = append(w.flow.Watched, model.Watched{
			Callee: callee, Package: watched, Location: at,
		})

		return
	}
}

func (w *walker) report(callee, reason string, at model.Location) {
	key := callee + "\x00" + reason
	if w.reported[key] {
		return
	}

	w.reported[key] = true
	w.flow.Unresolved = append(w.flow.Unresolved, model.Unresolved{
		EntryPoint: w.flow.EntryPoint,
		Reason:     reason,
		Location:   at,
	})
}

// place adds an operation as it is at this point of the walk: its {parameter}s
// are replaced by what the caller gave.
func (w *walker) place(
	operation model.Operation,
	function resolve.Target,
	scope values,
	when []string,
) {
	if len(w.flow.Operations) >= maxOperations {
		w.truncated = true
		w.report("", fmt.Sprintf(
			"the walk stopped after %d operations", maxOperations,
		), operation.Location)

		return
	}

	target, missing := operation.Target, []string(nil)
	if operation.Kind != model.HTTPCall {
		target, missing = fill(
			operation.Target, w.resolver.Parameters(function), scope,
		)
	}

	for _, name := range missing {
		reason := scope.why[name]
		if reason == "" {
			reason = "it is not given by the caller"
		}

		w.report(operation.Target, fmt.Sprintf(
			"the value of {%s} is not known: %s", name, reason,
		), scope.at)
	}

	operation.EntryPoint = w.flow.EntryPoint
	operation.Target = target
	operation.When = join(when)
	w.flow.Operations = append(w.flow.Operations, operation)
}
