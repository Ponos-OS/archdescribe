// Package resolve binds the calls and argument values found in the source
// files of one service to the symbols and constants defined in the same
// service. It is a pure function of the extracted facts: nothing is read from
// disk and nothing is guessed. What cannot be bound comes back with its
// reason.
package resolve

import (
	"slices"
	"strings"

	"github.com/kasir-barati/archdescribe/internal/model"
)

// Target is a symbol defined in the project. Symbol is the dotted path
// inside File, such as RabbitMqBroker.publish.
type Target struct {
	File   string
	Symbol string
}

// Resolution is what one call binds to. Reason says why Targets is empty.
type Resolution struct {
	Targets []Target
	Reason  string
}

func (r Resolution) Resolved() bool { return len(r.Targets) > 0 }

// Value is an argument or constant followed to a literal. Reason says why
// Text is empty.
type Value struct {
	Text   string
	Reason string
}

func (v Value) Resolved() bool { return v.Reason == "" }

type unit struct {
	file      model.SourceFile
	symbols   map[string]model.Symbol
	constants map[string][]model.Constant
	// assigned holds the calls whose result is kept in a variable, by the
	// qualified name of the variable.
	assigned map[string][]model.Call
	// fields holds the attributes of the classes by "Class.name".
	fields    map[string][]model.Attribute
	bindings  map[string]binding
	wildcards []string
}

type binding struct {
	module string
	name   string
}

// Resolver answers questions about one service. Build it with New and share
// it freely: it is read-only afterwards.
type Resolver struct {
	depth       int
	conventions Conventions
	units       map[string]*unit
	modules     map[string][]*unit
	namespaces  map[string]bool
	subclasses  map[Target][]Target
	// constructions are the calls that make an instance of a class.
	constructions map[Target][]construction
}

// Conventions is what the resolver cannot know about a language: how a file
// is named in an import, what the receiver is called inside a method, which
// methods have no body to call, and how a literal is written. The package
// of the language implements it.
type Conventions interface {
	// ModuleNames gives, for each path, every name an import can use for
	// that file. It gets all the paths at once because the answer can
	// depend on the files around one.
	ModuleNames(paths []string) map[string][]string
	// Qualify turns the module an import names, as written in file, into
	// a full module name. False when it points outside the project's tree.
	Qualify(file, module string) (string, bool)
	// Receivers are the names a method uses for the object it runs on.
	Receivers() []string
	// Abstract is true when method has no body of its own to call.
	Abstract(method, owner model.Symbol) bool
	// Literal reads an expression that is a plain string or number.
	Literal(expr string) (string, bool)
	// TypeName is the dotted name of the type a type annotation declares,
	// empty when it declares none.
	TypeName(annotation string) string
	// Pattern reads a string written with values inside it as the text with
	// each value kept between braces, such as userinfo:{user.id}.
	Pattern(expr string) (string, bool)
	// Callee reads a call written out and returns what is called.
	Callee(expr string) (string, bool)
	// Protocol is true for a class that describes what other classes do
	// without them naming it as a base.
	Protocol(class model.Symbol) bool
	// Result is the dotted name of the type a call gives, or a with
	// statement yields, for a function declared to return what the
	// annotation says.
	Result(annotation string) string
	// Constructor is the name of the method that makes an instance.
	Constructor() string
}

// New indexes the files of one service. depth is how many imports,
// re-exports, aliases and base classes one lookup follows.
func New(
	files []model.SourceFile,
	depth int,
	conventions Conventions,
) *Resolver {
	resolver := &Resolver{
		depth:       depth,
		conventions: conventions,
		units:       make(map[string]*unit, len(files)),
		modules:     map[string][]*unit{},
		namespaces:  map[string]bool{},
		subclasses:  map[Target][]Target{},
	}

	sorted := slices.Clone(files)
	slices.SortFunc(sorted, func(a, b model.SourceFile) int {
		return strings.Compare(a.Path, b.Path)
	})

	paths := make([]string, len(sorted))
	for i, file := range sorted {
		paths[i] = file.Path
	}

	names := conventions.ModuleNames(paths)

	for _, file := range sorted {
		resolver.add(file, names[file.Path])
	}

	for _, u := range resolver.sortedUnits() {
		resolver.bindImports(u)
	}

	resolver.indexSubclasses()
	resolver.indexConstructions()

	return resolver
}

func (r *Resolver) sortedUnits() []*unit {
	units := make([]*unit, 0, len(r.units))
	for _, u := range r.units {
		units = append(units, u)
	}

	slices.SortFunc(units, func(a, b *unit) int {
		return strings.Compare(a.file.Path, b.file.Path)
	})

	return units
}

func (r *Resolver) add(file model.SourceFile, names []string) {
	u := &unit{
		file:      file,
		symbols:   make(map[string]model.Symbol, len(file.Symbols)),
		constants: map[string][]model.Constant{},
		assigned:  map[string][]model.Call{},
		fields:    map[string][]model.Attribute{},
		bindings:  map[string]binding{},
		wildcards: nil,
	}

	for _, symbol := range file.Symbols {
		u.symbols[symbol.Qualified] = symbol
	}

	for _, constant := range file.Constants {
		u.constants[constant.Qualified] = append(
			u.constants[constant.Qualified],
			constant,
		)
	}

	for _, call := range file.Calls {
		if call.AssignedTo != "" {
			key := dotted(call.In, call.AssignedTo)
			u.assigned[key] = append(u.assigned[key], call)
		}
	}

	for _, attribute := range file.Attributes {
		if class := enclosingClass(u, attribute.In); class != "" {
			key := dotted(class, attribute.Name)
			u.fields[key] = append(u.fields[key], attribute)
		}
	}

	r.units[file.Path] = u

	for _, name := range names {
		r.modules[name] = append(r.modules[name], u)
		r.addNamespaces(name)
	}
}

func (r *Resolver) addNamespaces(module string) {
	for module = parent(module); module != ""; module = parent(module) {
		r.namespaces[module] = true
	}
}

func parent(dotted string) string {
	index := strings.LastIndex(dotted, ".")
	if index < 0 {
		return ""
	}

	return dotted[:index]
}
