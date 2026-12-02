package python

import (
	"path"
	"strings"

	"github.com/kasir-barati/archdescribe/internal/model"
)

const initFile = "__init__"

// ModuleNames lists, for each file, the names an import can use for it. A
// file is always importable by its path (src/app/orders.py as
// src.app.orders, src/app/__init__.py as src.app). When the directories
// above it are packages (each has an __init__.py), the directory where the
// packages start is a source root, so the file is also importable by the
// name below it (app.orders).
func (*Parser) ModuleNames(paths []string) map[string][]string {
	packages := map[string]bool{}

	for _, file := range paths {
		if path.Base(file) == initFile+".py" {
			packages[path.Dir(file)] = true
		}
	}

	names := make(map[string][]string, len(paths))

	for _, file := range paths {
		full := pathModule(file)
		names[file] = []string{full}

		if rooted := rootedModule(file, full, packages); rooted != full {
			names[file] = append(names[file], rooted)
		}
	}

	return names
}

func pathModule(file string) string {
	stem := strings.TrimSuffix(file, path.Ext(file))
	parts := strings.Split(stem, "/")

	if parts[len(parts)-1] == initFile {
		parts = parts[:len(parts)-1]
	}

	return strings.Join(parts, ".")
}

func rootedModule(file, full string, packages map[string]bool) string {
	dir := path.Dir(file)

	for dir != "." && packages[dir] {
		dir = path.Dir(dir)
	}

	if dir == "." {
		return full
	}

	return strings.TrimPrefix(full, strings.ReplaceAll(dir, "/", ".")+".")
}

// Qualify turns the module an import names, as written in file, into a full
// module name. A leading dot is the package of file, each further dot the
// package above it.
func (*Parser) Qualify(file, module string) (string, bool) {
	dots := len(module) - len(strings.TrimLeft(module, "."))
	if dots == 0 {
		return module, true
	}

	base := pathModule(file)
	if path.Base(file) != initFile+".py" {
		base = parentModule(base)
	}

	for range dots - 1 {
		if base == "" {
			return "", false
		}

		base = parentModule(base)
	}

	rest := module[dots:]

	switch {
	case base == "":
		return rest, true
	case rest == "":
		return base, true
	default:
		return base + "." + rest, true
	}
}

func parentModule(dotted string) string {
	index := strings.LastIndex(dotted, ".")
	if index < 0 {
		return ""
	}

	return dotted[:index]
}

// Receivers are the names a method uses for the object or class it runs on.
func (*Parser) Receivers() []string {
	return []string{"self", "cls"}
}

// Abstract reports whether method has no body of its own to call: it is
// marked abstractmethod, or its class is a Protocol.
func (*Parser) Abstract(method, owner model.Symbol) bool {
	for _, decorator := range method.Decorators {
		if strings.HasSuffix(decorator.Name, "abstractmethod") {
			return true
		}
	}

	for _, base := range owner.Bases {
		if base == "Protocol" || strings.HasSuffix(base, ".Protocol") {
			return true
		}
	}

	return false
}

// Literal reads an argument written as a plain quoted string or as digits.
// Prefixed strings (f"", b"") are not plain, and escape sequences are kept as
// written.
func (*Parser) Literal(expr string) (string, bool) {
	if expr != "" && strings.Trim(expr, "0123456789") == "" {
		return expr, true
	}

	if len(expr) < 2 || expr[0] != expr[len(expr)-1] ||
		(expr[0] != '"' && expr[0] != '\'') {
		return "", false
	}

	body := expr[1 : len(expr)-1]
	if strings.ContainsRune(body, rune(expr[0])) {
		return "", false
	}

	return body, true
}
