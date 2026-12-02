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

// TypeName is the dotted name of the type an annotation declares: the first
// member of a union that is not None, the argument of Optional and Annotated,
// and the name of a generic without its arguments.
func (*Parser) TypeName(annotation string) string {
	return typeName(annotation)
}

func typeName(annotation string) string {
	text := strings.Trim(strings.TrimSpace(annotation), `"'`)

	for _, wrapper := range []string{"Optional[", "Annotated[", "typing.Optional[", "typing.Annotated["} {
		if inner, found := strings.CutPrefix(text, wrapper); found {
			return typeName(firstArgument(strings.TrimSuffix(inner, "]")))
		}
	}

	for _, member := range splitTopLevel(text, '|') {
		member = strings.TrimSpace(member)
		if member != "None" && member != "" {
			base, _, _ := strings.Cut(member, "[")

			return strings.TrimSpace(base)
		}
	}

	return ""
}

func firstArgument(text string) string {
	if parts := splitTopLevel(text, ','); len(parts) > 0 {
		return parts[0]
	}

	return text
}

// splitTopLevel splits at separator outside of brackets.
func splitTopLevel(text string, separator rune) []string {
	var (
		parts []string
		depth int
		start int
	)

	for i, char := range text {
		switch char {
		case '[', '(', '{':
			depth++
		case ']', ')', '}':
			depth--
		case separator:
			if depth == 0 {
				parts = append(parts, text[start:i])
				start = i + 1
			}
		}
	}

	return append(parts, text[start:])
}

// Pattern reads an f-string as the text it is written with, every
// replacement field kept between braces as written without its format:
// f"userinfo:{user.id!r:>5}" is userinfo:{user.id}.
func (*Parser) Pattern(expr string) (string, bool) {
	quote := strings.IndexAny(expr, `"'`)
	if quote < 1 || !isFormatPrefix(expr[:quote]) {
		return "", false
	}

	body := expr[quote:]
	width := 1

	if strings.HasPrefix(body, `"""`) || strings.HasPrefix(body, "'''") {
		width = tripleQuote
	}

	if len(body) < 2*width || body[0] != body[len(body)-1] {
		return "", false
	}

	return simplifyFields(body[width : len(body)-width]), true
}

const tripleQuote = 3

// isFormatPrefix says whether what comes before the quote is the prefix of
// a formatted string: letters of string prefixes only, an f among them and no
// b.
func isFormatPrefix(prefix string) bool {
	lower := strings.ToLower(prefix)

	return strings.Trim(lower, "rfbu") == "" &&
		strings.Contains(lower, "f") && !strings.Contains(lower, "b")
}

func simplifyFields(body string) string {
	var out strings.Builder

	for i := 0; i < len(body); i++ {
		switch {
		case strings.HasPrefix(body[i:], "{{"),
			strings.HasPrefix(body[i:], "}}"):
			out.WriteByte(body[i])

			i++
		case body[i] == '{':
			end := matchingBrace(body, i)
			field := body[i+1 : end]

			for _, mark := range []string{"!", ":"} {
				if cut := strings.Index(field, mark); cut >= 0 {
					field = field[:cut]
				}
			}

			out.WriteString("{" + strings.TrimSpace(field) + "}")

			i = end
		default:
			out.WriteByte(body[i])
		}
	}

	return out.String()
}

func matchingBrace(body string, open int) int {
	depth := 0

	for i := open; i < len(body); i++ {
		switch body[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}

	return len(body) - 1
}

// Callee reads a call written out, f(a, b), and returns what is called.
func (*Parser) Callee(expr string) (string, bool) {
	expr = strings.TrimSpace(expr)

	head, _, found := strings.Cut(expr, "(")
	if !found || !strings.HasSuffix(expr, ")") || head == "" ||
		strings.ContainsAny(head, " []{}'\"+-*/") {
		return "", false
	}

	return head, true
}

// Protocol says whether a class only describes what other classes do, without
// them naming it as a base: its methods are implemented by any class that has
// them.
func (*Parser) Protocol(class model.Symbol) bool {
	for _, base := range class.Bases {
		if base == "Protocol" || strings.HasSuffix(base, ".Protocol") {
			return true
		}
	}

	return false
}

// Result is the type a call gives, or a with statement yields, for a function
// declared to return it: what a generator or an awaitable holds, otherwise
// the declared type itself.
func (*Parser) Result(annotation string) string {
	text := strings.Trim(strings.TrimSpace(annotation), `"'`)

	base, inner, generic := strings.Cut(text, "[")
	if generic {
		last := base[strings.LastIndex(base, ".")+1:]

		switch last {
		case "AsyncGenerator", "Generator", "AsyncIterator", "Iterator",
			"AsyncIterable", "Iterable", "Awaitable":
			return typeName(firstArgument(strings.TrimSuffix(inner, "]")))
		}
	}

	return typeName(text)
}

// Constructor is the name of the method that makes an instance of a class.
func (*Parser) Constructor() string {
	return "__init__"
}
