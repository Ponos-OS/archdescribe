package config

import (
	"slices"

	"go.yaml.in/yaml/v3"
)

// Rule is a detector written in the configuration: a call to Call is an
// operation of Kind on the target in one of its arguments.
type Rule struct {
	Name string
	Call string
	Kind string
	// Index is the position of the argument, used when Keyword is empty.
	Index   int
	Keyword string
	System  string
	// Line is where the rule is in the file.
	Line int
}

// Detectors is the detectors section of the file.
type Detectors struct {
	Rules []Rule
	// Disable names the built-in detectors that are switched off.
	Disable []string
}

func (r *reader) detectors(root object, known Known) Detectors {
	detectors := Detectors{Rules: []Rule{}, Disable: []string{}}

	f := r.field(root, "detectors", false)
	if !f.present() {
		return detectors
	}

	section := r.object(f.path, f.node, "rules", "disable")
	detectors.Rules = r.rules(section, known)
	detectors.Disable = r.disabled(section, known)

	return detectors
}

func (r *reader) rules(section object, known Known) []Rule {
	items := r.list(section, "rules", false)
	rules := make([]Rule, 0, len(items))
	names := map[string]int{}

	for i, item := range items {
		path := itemPath(join(section.path, "rules"), i)
		rule := r.rule(path, item, known)

		if first, seen := names[rule.Name]; seen && rule.Name != "" {
			r.addf(
				item,
				"%s.name %q is already used by %s.name",
				path,
				rule.Name,
				itemPath(join(section.path, "rules"), first),
			)
		}

		names[rule.Name] = i

		rules = append(rules, rule)
	}

	return rules
}

func (r *reader) rule(path string, item *yaml.Node, known Known) Rule {
	obj := r.object(path, item, "name", "call", "kind", "target", "system")
	rule := Rule{Line: item.Line}

	rule.Name, _ = r.text(obj, "name", true)
	rule.Call, _ = r.text(obj, "call", true)
	rule.System, _ = r.text(obj, "system", false)

	kind, kindField := r.text(obj, "kind", true)
	if kindField.present() && !slices.Contains(known.OperationKinds, kind) {
		r.addf(
			kindField.node,
			"%s %q is not an operation kind; known kinds: %s",
			kindField.path,
			kind,
			joinNames(known.OperationKinds),
		)
	}

	rule.Kind = kind
	rule.Index, rule.Keyword = r.target(obj)

	return rule
}

// target reads which argument holds the table, queue, key or URL: a
// position, or the name of a keyword argument.
func (r *reader) target(obj object) (int, string) {
	f := r.field(obj, "target", true)
	if !f.present() {
		return 0, ""
	}

	var position int
	if f.node.Tag == "!!int" && f.node.Decode(&position) == nil &&
		position >= 0 {
		return position, ""
	}

	if f.node.Tag == yamlString && f.node.Value != "" {
		return 0, f.node.Value
	}

	r.addf(
		f.node,
		"%s must be the position of the argument (0, 1, ...) or the name of a keyword argument",
		f.path,
	)

	return 0, ""
}

func (r *reader) disabled(section object, known Known) []string {
	items := r.list(section, "disable", false)
	names := make([]string, 0, len(items))

	for i, item := range items {
		path := itemPath(join(section.path, "disable"), i)

		if item.Kind != yaml.ScalarNode || item.Tag != yamlString {
			r.addf(item, "%s must be a string", path)

			continue
		}

		if !slices.Contains(known.Detectors, item.Value) {
			r.addf(
				item,
				"%s %q is not a built-in detector; built-in detectors: %s",
				path,
				item.Value,
				joinNames(known.Detectors),
			)

			continue
		}

		names = append(names, item.Value)
	}

	return names
}
