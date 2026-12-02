package model

type SymbolKind string

const (
	Class    SymbolKind = "class"
	Function SymbolKind = "function"
	Method   SymbolKind = "method"
)

// SourceFile is what extract read from one source file, before anything is
// resolved or detected.
type SourceFile struct {
	Path         string        `json:"path"`
	Symbols      []Symbol      `json:"symbols"`
	Imports      []Import      `json:"imports"`
	Calls        []Call        `json:"calls"`
	Constants    []Constant    `json:"constants"`
	Attributes   []Attribute   `json:"attributes"`
	Branches     []Branch      `json:"branches"`
	Comments     []RawComment  `json:"comments"`
	SyntaxErrors []SyntaxError `json:"syntaxErrors"`
}

// Symbol is a class, function or method. Qualified is the dotted path of the
// names enclosing it in the file, such as Orders.create.
type Symbol struct {
	Kind       SymbolKind  `json:"kind"`
	Name       string      `json:"name"`
	Qualified  string      `json:"qualified"`
	Line       int         `json:"line"`
	EndLine    int         `json:"endLine"`
	Async      bool        `json:"async,omitempty"`
	Bases      []string    `json:"bases,omitempty"`
	Decorators []Decorator `json:"decorators,omitempty"`
	// Returns is the declared return type as written, empty when none.
	Returns string `json:"returns,omitempty"`
	// Parameters are the named parameters of a function, in order.
	Parameters []Parameter `json:"parameters,omitempty"`
	// Doc is the documentation string of the symbol as written between its
	// quotes, empty when it has none.
	Doc string `json:"doc,omitempty"`
}

// Parameter is a parameter of a function with its declared type as written,
// empty when it has none.
type Parameter struct {
	Name       string `json:"name"`
	Annotation string `json:"annotation,omitempty"`
}

// Attribute is a field of a class: declared in its body with a type, or
// assigned or declared on the instance inside a method. In is the qualified
// name of the class or method it is in.
type Attribute struct {
	Name       string `json:"name"`
	In         string `json:"in"`
	Annotation string `json:"annotation,omitempty"`
	Value      string `json:"value,omitempty"`
	Line       int    `json:"line"`
}

// Branch is one arm of an if statement: the code on lines Line to EndLine of
// the symbol In runs only when Condition holds ("else" for the last arm).
type Branch struct {
	In        string `json:"in,omitempty"`
	Line      int    `json:"line"`
	EndLine   int    `json:"endLine"`
	Condition string `json:"condition"`
}

// Decorator is the expression applied above a symbol, such as
// router.post("/orders", status_code=201).
type Decorator struct {
	Name      string     `json:"name"`
	Arguments []Argument `json:"arguments,omitempty"`
	Line      int        `json:"line"`
}

// Argument is one argument of a call or decorator, with its source text.
// Name is the keyword for a keyword argument, and "*" or "**" for an
// unpacked one.
type Argument struct {
	Name  string `json:"name,omitempty"`
	Value string `json:"value"`
}

// Import is one import statement. Module keeps relative dots as written.
type Import struct {
	Module   string         `json:"module"`
	Alias    string         `json:"alias,omitempty"`
	Names    []ImportedName `json:"names,omitempty"`
	Wildcard bool           `json:"wildcard,omitempty"`
	Line     int            `json:"line"`
}

type ImportedName struct {
	Name  string `json:"name"`
	Alias string `json:"alias,omitempty"`
}

// Call is a call expression. In is the qualified name of the symbol it sits
// in, empty at module level.
//
// AssignedTo is the name the result is kept in when the call is the whole
// right side of an assignment, such as router in router = APIRouter().
type Call struct {
	Callee     string     `json:"callee"`
	Arguments  []Argument `json:"arguments,omitempty"`
	In         string     `json:"in,omitempty"`
	AssignedTo string     `json:"assignedTo,omitempty"`
	Line       int        `json:"line"`
}

type ValueKind string

const (
	// StringValue and NumberValue are literals; Value of a string is the text
	// between the quotes, escape sequences as written.
	StringValue ValueKind = "string"
	NumberValue ValueKind = "number"
	// NameValue is another name, such as QUEUE = names.ORDERS; Value is it.
	NameValue ValueKind = "name"
	// ExpressionValue is anything else, such as a call or an f-string; Value
	// is its source text.
	ExpressionValue ValueKind = "expression"
)

// Constant is a name assigned once at module level or directly in a class
// body. Qualified is the dotted path in the file, such as Queues.ORDERS.
type Constant struct {
	Name      string    `json:"name"`
	Qualified string    `json:"qualified"`
	Kind      ValueKind `json:"kind"`
	Value     string    `json:"value"`
	Line      int       `json:"line"`
}

// RawComment is a comment as written, comment marker included. Content is
// what it says: the marker and the space after it taken off, trailing spaces
// too.
type RawComment struct {
	Text    string `json:"text"`
	Content string `json:"content"`
	Line    int    `json:"line"`
}

type SyntaxError struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
}
