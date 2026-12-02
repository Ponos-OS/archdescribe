package c4

import (
	"slices"
	"strings"

	"github.com/kasir-barati/archdescribe/internal/emit"
)

const projectKey = "project"

// Options are what the c4 format accepts.
type Options struct {
	// Project is the LikeC4 project name, which must be unique among the
	// projects published together.
	Project string
}

func parseOptions(raw map[string]any) (Options, []emit.OptionError) {
	var problems []emit.OptionError

	keys := make([]string, 0, len(raw))
	for key := range raw {
		keys = append(keys, key)
	}

	slices.Sort(keys)

	for _, key := range keys {
		if key != projectKey {
			problems = append(problems, emit.OptionError{
				Key:     key,
				Message: "is not accepted by c4; accepted options: " + projectKey,
			})
		}
	}

	project, isString := raw[projectKey].(string)

	switch {
	case raw[projectKey] == nil:
		problems = append(problems, emit.OptionError{
			Key:     projectKey,
			Message: "is required by c4",
		})
	case !isString || strings.TrimSpace(project) == "":
		problems = append(problems, emit.OptionError{
			Key:     projectKey,
			Message: "must be a non-empty string",
		})
	case strings.ContainsAny(project, ".@#") || project == "default":
		problems = append(problems, emit.OptionError{
			Key:     projectKey,
			Message: `must not be "default" or contain ".", "@" or "#"`,
		})
	}

	return Options{Project: project}, problems
}
