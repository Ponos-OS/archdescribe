package resolve

import "strings"

func dotted(left, right string) string {
	switch {
	case left == "":
		return right
	case right == "":
		return left
	default:
		return left + "." + right
	}
}

func (r *Resolver) bindImports(u *unit) {
	for _, imported := range u.file.Imports {
		module, ok := r.conventions.Qualify(u.file.Path, imported.Module)
		if !ok {
			continue
		}

		switch {
		case imported.Wildcard:
			u.wildcards = append(u.wildcards, module)
		case len(imported.Names) > 0:
			for _, name := range imported.Names {
				u.bindings[boundName(name.Alias, name.Name)] = binding{
					module: module,
					name:   name.Name,
				}
			}
		case imported.Alias != "":
			u.bindings[imported.Alias] = binding{module: module, name: ""}
		default:
			head, _, _ := strings.Cut(module, ".")
			u.bindings[head] = binding{module: head, name: ""}
		}
	}
}

func boundName(alias, name string) string {
	if alias != "" {
		return alias
	}

	return name
}

// moduleNamed finds the module of a full name: a file of the project, a
// package that only has files below it, or nothing.
func (r *Resolver) moduleNamed(name string) entity {
	switch found := r.modules[name]; len(found) {
	case 0:
		if r.namespaces[name] {
			return entity{kind: kindModule, unit: nil, name: name, reason: ""}
		}

		return noEntity("imported from outside the project: " + name)
	case 1:
		return entity{kind: kindModule, unit: found[0], name: name, reason: ""}
	default:
		return noEntity("more than one file is the module " + name)
	}
}
