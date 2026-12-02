// Package config loads and validates archdescribe.yaml. Every problem is
// reported in one run, so a file is fixed in one pass.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	supportedVersion = 1
	unresolvedWarn   = "warn"
	unresolvedError  = "error"
	maxResolveDepth  = 50
)

// DefaultResolveDepth is used when resolve.depth is not set.
const DefaultResolveDepth = 8

// OptionError is one option a format does not accept.
type OptionError struct {
	Key     string
	Message string
}

// OptionsValidator checks the options of one output format.
type OptionsValidator func(options map[string]any) []OptionError

// Known is what the tool supports, which the file is checked against.
type Known struct {
	Languages []string
	Formats   map[string]OptionsValidator
}

type Service struct {
	Name     string
	Root     string
	Language string
}

type Output struct {
	Format  string
	Dir     string
	Options map[string]any
}

// Config is a valid configuration with every path made absolute.
type Config struct {
	// Dir is the absolute directory holding the file; the paths written in
	// the file are relative to it.
	Dir           string
	Services      []Service
	ExtractionDir string
	Outputs       []Output
	Ignore        []string
	// FailOnUnresolved is true when unresolved is error.
	FailOnUnresolved bool
	// ResolveDepth is how many imports, re-exports, aliases and base classes
	// one lookup follows before giving up.
	ResolveDepth int
}

// Load reads and validates the file at path. Paths inside it are relative to
// the directory holding it.
func Load(path string, known Known) (Config, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return Config{}, fmt.Errorf("reading the configuration: %w", err)
	}

	var document yaml.Node

	if yamlErr := yaml.Unmarshal(data, &document); yamlErr != nil {
		return Config{}, ProblemError{
			File:    path,
			Line:    1,
			Message: yamlErr.Error(),
		}
	}

	if document.Kind != yaml.DocumentNode || len(document.Content) == 0 {
		return Config{}, ProblemError{
			File:    path,
			Line:    1,
			Message: "the file is empty",
		}
	}

	base, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return Config{}, fmt.Errorf("locating the configuration: %w", err)
	}

	rd := &reader{file: path, problems: nil}
	cfg := rd.config(document.Content[0], base, known)

	if len(rd.problems) > 0 {
		sort.SliceStable(rd.problems, func(i, j int) bool {
			return rd.problems[i].Line < rd.problems[j].Line
		})

		return Config{}, joinProblemErrors(rd.problems)
	}

	return cfg, nil
}

func joinProblemErrors(problems []ProblemError) error {
	errs := make([]error, len(problems))
	for i, problem := range problems {
		errs[i] = problem
	}

	return errors.Join(errs...)
}

func (r *reader) config(node *yaml.Node, base string, known Known) Config {
	root := r.object(
		"",
		node,
		"version",
		"services",
		"extraction",
		"outputs",
		"ignore",
		"unresolved",
		"resolve",
		"detectors",
	)

	r.version(root)

	services, roots := r.services(root, base, known)
	outputs, dirs := r.outputs(root, base, known)

	cfg := Config{
		Dir:              base,
		Services:         services,
		ExtractionDir:    r.extraction(root, base),
		Outputs:          outputs,
		Ignore:           r.ignore(root),
		FailOnUnresolved: r.unresolved(root),
		ResolveDepth:     r.resolveDepth(root),
	}

	r.detectors(root)
	r.checkLayout(roots, dirs)

	return cfg
}

func (r *reader) version(root object) {
	version, f := r.integer(root, "version")
	if f.present() && version != supportedVersion {
		r.addf(
			f.node,
			"version %d is not supported; supported versions: %d",
			version,
			supportedVersion,
		)
	}
}

func (r *reader) unresolved(root object) bool {
	value, f := r.text(root, "unresolved", false)
	if !f.present() {
		return false
	}

	switch value {
	case unresolvedWarn:
		return false
	case unresolvedError:
		return true
	default:
		r.addf(
			f.node,
			"unresolved %q is not accepted; accepted values: %s, %s",
			value,
			unresolvedWarn,
			unresolvedError,
		)

		return false
	}
}

func (r *reader) resolveDepth(root object) int {
	f := r.field(root, "resolve", false)
	if !f.present() {
		return DefaultResolveDepth
	}

	depth, df := r.integer(r.object(f.path, f.node, "depth"), "depth")
	if !df.present() {
		return DefaultResolveDepth
	}

	if depth < 1 || depth > maxResolveDepth {
		r.addf(
			df.node,
			"resolve.depth %d is not accepted; accepted values: 1 to %d",
			depth,
			maxResolveDepth,
		)

		return DefaultResolveDepth
	}

	return depth
}

func (r *reader) ignore(root object) []string {
	items := r.list(root, "ignore", false)
	globs := make([]string, 0, len(items))

	for i, item := range items {
		path := itemPath("ignore", i)

		if item.Kind != yaml.ScalarNode || item.Tag != "!!str" {
			r.addf(item, "%s must be a string", path)

			continue
		}

		if !validGlob(item.Value) {
			r.addf(item, "%s %q is not a valid glob", path, item.Value)

			continue
		}

		globs = append(globs, item.Value)
	}

	return globs
}

func (r *reader) detectors(root object) {
	f := r.field(root, "detectors", false)
	if !f.present() {
		return
	}

	detectors := r.object(f.path, f.node, "rules")

	for i, rule := range r.list(detectors, "rules", false) {
		if rule.Kind != yaml.MappingNode {
			r.addf(rule, "%s must be a mapping", itemPath(f.path+".rules", i))
		}
	}
}

func joinNames(names []string) string {
	sorted := slices.Clone(names)
	slices.Sort(sorted)

	return strings.Join(sorted, ", ")
}
