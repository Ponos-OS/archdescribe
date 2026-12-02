package detect

import (
	"fmt"
	"slices"

	"github.com/kasir-barati/archdescribe/internal/model"
)

// Rule makes a call to one function an operation, without any code: the
// wrappers of a project are described in the configuration.
type Rule struct {
	Name string
	// Call is the dotted name of the function: the name an import uses for
	// its file, then the symbol (shop.queues.Publisher.send), or the dotted
	// name of a library function as imported (redis.asyncio.Redis.get).
	Call string
	Kind model.OperationKind
	// Index is the position of the argument that holds the table, queue,
	// key or URL, used when Keyword is empty.
	Index   int
	Keyword string
	// System names what the operation talks to; empty when it is not known.
	System string
}

// Operations applies the rules to every call of the service.
func Operations(rules []Rule, input Input) Result {
	var result Result

	for _, file := range input.Files {
		for _, call := range file.Calls {
			for _, rule := range rules {
				if rule.matches(input, file.Path, call) {
					result.Add(rule.operation(input, file.Path, call))
				}
			}
		}
	}

	return result
}

func (r Rule) matches(input Input, file string, call model.Call) bool {
	reference := input.Resolver.Reference(file, call.In, call.Callee)

	if reference.External != "" {
		return reference.External == r.Call
	}

	resolution := input.Resolver.Call(file, call)
	for _, target := range resolution.Targets {
		if slices.Contains(input.Resolver.Names(target), r.Call) {
			return true
		}
	}

	return false
}

func (r Rule) operation(input Input, file string, call model.Call) Result {
	location := model.Location{File: file, Line: call.Line}

	argument, found := r.argument(call)
	if !found {
		return unresolvedOperation(r, location, "the call has no such argument")
	}

	value := input.Resolver.Value(file, call.In, argument)
	if !value.Resolved() {
		return unresolvedOperation(r, location, value.Reason)
	}

	return Result{Operations: []model.Operation{{
		Kind:     r.Kind,
		Target:   value.Text,
		System:   r.System,
		Origin:   model.Detected,
		Location: location,
	}}}
}

func (r Rule) argument(call model.Call) (string, bool) {
	if r.Keyword != "" {
		for _, argument := range call.Arguments {
			if argument.Name == r.Keyword {
				return argument.Value, true
			}
		}

		return "", false
	}

	position := 0

	for _, argument := range call.Arguments {
		if argument.Name != "" {
			continue
		}

		if position == r.Index {
			return argument.Value, true
		}

		position++
	}

	return "", false
}

func unresolvedOperation(
	rule Rule,
	location model.Location,
	reason string,
) Result {
	return Result{Unresolved: []model.Unresolved{{
		Reason: fmt.Sprintf(
			"rule %s: the target of %s is not known: %s",
			rule.Name,
			rule.Call,
			reason,
		),
		Location: location,
	}}}
}
