package flow

import (
	"regexp"
	"slices"
	"strings"

	"github.com/kasir-barati/archdescribe/internal/model"
	"github.com/kasir-barati/archdescribe/internal/resolve"
)

const (
	positionalSplat = "*"
	keywordSplat    = "**"
)

var placeholder = regexp.MustCompile(`\{([^{}]+)\}`)

// fill replaces each {name} of text that is a parameter by what is known of
// it; the names it has nothing for are returned and kept as written. The text
// that is put in is not read again.
func fill(
	text string,
	parameters []string,
	scope values,
) (string, []string) {
	var missing []string

	filled := placeholder.ReplaceAllStringFunc(text, func(match string) string {
		name := match[1 : len(match)-1]
		if !slices.Contains(parameters, name) {
			return match
		}

		if value, known := scope.text[name]; known {
			return value
		}

		missing = append(missing, name)

		return match
	})

	return filled, missing
}

// bind gives each parameter of target what the call passes for it.
func (w *walker) bind(
	from resolve.Target,
	call model.Call,
	target resolve.Target,
	caller values,
) values {
	parameters := w.resolver.Parameters(target)
	bound := noValues()
	bound.at = model.Location{File: from.File, Line: call.Line}
	position := 0

	for _, argument := range call.Arguments {
		name := argument.Name

		switch name {
		case positionalSplat, keywordSplat:
			position = len(parameters)

			continue
		case "":
			if position >= len(parameters) {
				continue
			}

			name = parameters[position]
			position++
		}

		if !slices.Contains(parameters, name) {
			continue
		}

		text, why := w.argument(from, call.In, argument.Value, caller)
		if why != "" {
			bound.why[name] = why

			continue
		}

		bound.text[name] = text
	}

	return bound
}

// argument is what an argument written in the function in of the file stands
// for: a literal or constant, a string with values in it, or what the caller
// of that function passed when it is one of its parameters.
func (w *walker) argument(
	from resolve.Target,
	in, expression string,
	caller values,
) (string, string) {
	expression = strings.TrimSpace(expression)

	if text, known := caller.text[expression]; known {
		return text, ""
	}

	if why, unknown := caller.why[expression]; unknown {
		return "", why
	}

	value := w.resolver.Text(from.File, in, expression)
	if !value.Resolved() {
		return "", value.Reason
	}

	text, _ := fill(value.Text, namesIn(value.Text), caller)

	return text, ""
}

// namesIn are the {name}s written in text.
func namesIn(text string) []string {
	matches := placeholder.FindAllStringSubmatch(text, -1)
	names := make([]string, 0, len(matches))

	for _, match := range matches {
		names = append(names, match[1])
	}

	return names
}
