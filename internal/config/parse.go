package config

import (
	"os"
	"path/filepath"
	"slices"

	"go.yaml.in/yaml/v3"
)

// located is a path of the file with where it was written.
type located struct {
	path     string
	written  string
	absolute string
	node     *yaml.Node
}

func (r *reader) services(
	root object,
	base string,
	known Known,
) ([]Service, []located) {
	var (
		services []Service
		roots    []located
	)

	items := r.list(root, "services", true)
	if node := root.values["services"]; node != nil && len(items) == 0 {
		r.addf(node, "services must list at least one service")
	}

	names := map[string]int{}

	for i, item := range items {
		path := itemPath("services", i)
		obj := r.object(path, item, "name", "root", "language")
		name, nameField := r.text(obj, "name", true)
		language, languageField := r.text(obj, "language", true)
		rootDir, rootField := r.text(obj, "root", true)

		r.uniqueName(names, i, name, nameField)
		r.knownLanguage(known, language, languageField)

		if !rootField.present() {
			continue
		}

		dir := r.directory(rootField, rootDir, base, true)
		roots = append(roots, located{
			path:     rootField.path,
			written:  rootDir,
			absolute: dir,
			node:     rootField.node,
		})
		services = append(
			services,
			Service{Name: name, Root: dir, Language: language},
		)
	}

	return services, roots
}

func (r *reader) uniqueName(
	names map[string]int,
	index int,
	name string,
	f field,
) {
	if !f.present() {
		return
	}

	if first, seen := names[name]; seen {
		r.addf(
			f.node,
			"%s %q is already used by %s",
			f.path,
			name,
			itemPath("services", first)+".name",
		)
	}

	names[name] = index
}

func (r *reader) knownLanguage(known Known, language string, f field) {
	if !f.present() || slices.Contains(known.Languages, language) {
		return
	}

	r.addf(
		f.node,
		"%s %q is not a known language; known languages: %s",
		f.path,
		language,
		joinNames(known.Languages),
	)
}

func (r *reader) extraction(root object, base string) string {
	f := r.field(root, "extraction", true)
	if !f.present() {
		return ""
	}

	obj := r.object(f.path, f.node, "dir")
	dir, dirField := r.text(obj, "dir", true)

	if !dirField.present() {
		return ""
	}

	return r.directory(dirField, dir, base, false)
}

func (r *reader) outputs(
	root object,
	base string,
	known Known,
) ([]Output, []located) {
	var (
		outputs []Output
		dirs    []located
	)

	for i, item := range r.list(root, "outputs", true) {
		path := itemPath("outputs", i)
		obj := r.object(path, item, "format", "dir", "options")
		format, formatField := r.text(obj, "format", true)
		dir, dirField := r.text(obj, "dir", true)
		options := r.options(obj, format, formatField, known)

		if !dirField.present() {
			continue
		}

		absolute := r.directory(dirField, dir, base, false)
		dirs = append(dirs, located{
			path:     dirField.path,
			written:  dir,
			absolute: absolute,
			node:     dirField.node,
		})
		outputs = append(
			outputs,
			Output{Format: format, Dir: absolute, Options: options},
		)
	}

	return outputs, dirs
}

func (r *reader) options(
	obj object,
	format string,
	formatField field,
	known Known,
) map[string]any {
	validate, ok := known.Formats[format]

	if formatField.present() && !ok {
		r.addf(
			formatField.node,
			"%s %q is not a known format; known formats: %s",
			formatField.path,
			format,
			joinNames(formatNames(known)),
		)
	}

	f := r.field(obj, "options", false)
	options := map[string]any{}

	if f.present() {
		if f.node.Kind != yaml.MappingNode {
			r.addf(f.node, "%s must be a mapping", f.path)

			return options
		}

		if err := f.node.Decode(&options); err != nil {
			r.addf(f.node, "%s is not readable: %v", f.path, err)

			return options
		}
	}

	if !ok {
		return options
	}

	for _, problem := range validate(options) {
		r.addf(
			optionNode(f, obj, problem.Key),
			"%s.%s %s",
			join(obj.path, "options"),
			problem.Key,
			problem.Message,
		)
	}

	return options
}

func optionNode(options field, obj object, key string) *yaml.Node {
	if options.present() {
		for i := 0; i+1 < len(options.node.Content); i += 2 {
			if options.node.Content[i].Value == key {
				return options.node.Content[i]
			}
		}

		return options.node
	}

	return obj.node
}

func formatNames(known Known) []string {
	names := make([]string, 0, len(known.Formats))
	for name := range known.Formats {
		names = append(names, name)
	}

	return names
}

// directory resolves written against base. A directory that must exist and
// does not, or that exists but is not a directory, is reported.
func (r *reader) directory(
	f field,
	written, base string,
	mustExist bool,
) string {
	absolute := filepath.Join(base, written)
	if filepath.IsAbs(written) {
		absolute = filepath.Clean(written)
	}

	info, err := os.Stat(absolute)

	switch {
	case err != nil && !mustExist:
		return absolute
	case err != nil:
		r.addf(
			f.node,
			"%s %q does not exist%s",
			f.path,
			written,
			suggestion(written, absolute),
		)
	case !info.IsDir():
		r.addf(f.node, "%s %q is not a directory", f.path, written)
	}

	return absolute
}
