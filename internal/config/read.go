package config

import (
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// ProblemError is one thing wrong with the configuration file.
type ProblemError struct {
	File    string
	Line    int
	Message string
}

func (p ProblemError) Error() string {
	return fmt.Sprintf("%s:%d: %s", p.File, p.Line, p.Message)
}

type reader struct {
	file     string
	problems []ProblemError
}

func (r *reader) addf(node *yaml.Node, format string, args ...any) {
	r.problems = append(
		r.problems,
		ProblemError{
			File:    r.file,
			Line:    node.Line,
			Message: fmt.Sprintf(format, args...),
		},
	)
}

type field struct {
	path string
	node *yaml.Node
}

func (f field) present() bool { return f.node != nil }

type object struct {
	path   string
	node   *yaml.Node
	values map[string]*yaml.Node
	keys   map[string]*yaml.Node
}

func join(path, key string) string {
	if path == "" {
		return key
	}

	return path + "." + key
}

func (r *reader) object(
	path string,
	node *yaml.Node,
	accepted ...string,
) object {
	obj := object{
		path:   path,
		node:   node,
		values: map[string]*yaml.Node{},
		keys:   map[string]*yaml.Node{},
	}

	if node.Kind != yaml.MappingNode {
		r.addf(node, "%s must be a mapping", displayPath(path))

		return obj
	}

	for i := 0; i+1 < len(node.Content); i += 2 {
		key, value := node.Content[i], node.Content[i+1]

		switch {
		case !slices.Contains(accepted, key.Value):
			r.addf(
				key,
				"%s is not a known key; accepted keys: %s",
				join(path, key.Value),
				strings.Join(accepted, ", "),
			)
		case obj.keys[key.Value] != nil:
			r.addf(key, "%s is set more than once", join(path, key.Value))
		default:
			obj.keys[key.Value] = key
			obj.values[key.Value] = value
		}
	}

	return obj
}

func displayPath(path string) string {
	if path == "" {
		return "the file"
	}

	return path
}

func (r *reader) field(obj object, key string, required bool) field {
	path := join(obj.path, key)
	node, ok := obj.values[key]

	if !ok {
		if required && obj.node.Kind == yaml.MappingNode {
			r.addf(obj.node, "%s is required", path)
		}

		return field{path: path, node: nil}
	}

	return field{path: path, node: node}
}

func (r *reader) text(obj object, key string, required bool) (string, field) {
	f := r.field(obj, key, required)
	if !f.present() {
		return "", f
	}

	if f.node.Kind != yaml.ScalarNode || f.node.Tag != yamlString {
		r.addf(f.node, "%s must be a string", f.path)

		return "", field{path: f.path, node: nil}
	}

	if strings.TrimSpace(f.node.Value) == "" {
		r.addf(f.node, "%s must not be empty", f.path)

		return "", field{path: f.path, node: nil}
	}

	return f.node.Value, f
}

func (r *reader) list(obj object, key string, required bool) []*yaml.Node {
	f := r.field(obj, key, required)
	if !f.present() {
		return nil
	}

	if f.node.Kind != yaml.SequenceNode {
		r.addf(f.node, "%s must be a list", f.path)

		return nil
	}

	return f.node.Content
}

func (r *reader) integer(obj object, key string) (int, field) {
	f := r.field(obj, key, true)
	if !f.present() {
		return 0, f
	}

	var value int

	if f.node.Tag != "!!int" || f.node.Decode(&value) != nil {
		r.addf(f.node, "%s must be an integer", f.path)

		return 0, field{path: f.path, node: nil}
	}

	return value, f
}

func itemPath(path string, index int) string {
	return fmt.Sprintf("%s[%d]", path, index)
}
