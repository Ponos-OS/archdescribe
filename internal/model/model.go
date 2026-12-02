// Package model holds the extracted files: what extract finds in the source
// and what every output format is generated from.
package model

type OperationKind string

const (
	DBRead          OperationKind = "db.read"
	DBInsert        OperationKind = "db.insert"
	DBUpdate        OperationKind = "db.update"
	DBDelete        OperationKind = "db.delete"
	CacheRead       OperationKind = "cache.read"
	CacheWrite      OperationKind = "cache.write"
	CacheDelete     OperationKind = "cache.delete"
	CacheInvalidate OperationKind = "cache.invalidate"
	BrokerPublish   OperationKind = "broker.publish"
	BrokerConsume   OperationKind = "broker.consume"
	HTTPCall        OperationKind = "http.call"
)

// OperationKinds lists every operation kind, so a format can check that it
// handles each of them. Add a new kind here as well as above.
func OperationKinds() []OperationKind {
	return []OperationKind{
		DBRead, DBInsert, DBUpdate, DBDelete,
		CacheRead, CacheWrite, CacheDelete, CacheInvalidate,
		BrokerPublish, BrokerConsume,
		HTTPCall,
	}
}

type Origin string

const Declared Origin = "declared"

type EntryPointKind string

const (
	HTTP     EntryPointKind = "http"
	Message  EntryPointKind = "message"
	Schedule EntryPointKind = "schedule"
	Command  EntryPointKind = "command"
)

// Span is the code a comment, an operation or an entry point is about: a
// whole function (Symbol, with its first and last line), or the lines of the
// statement a comment sits above.
type Span struct {
	Symbol string `json:"symbol,omitempty"`
	From   int    `json:"from"`
	To     int    `json:"to"`
}

// Location is a position in the source of a service, relative to its root.
type Location struct {
	File string `json:"file"`
	Line int    `json:"line"`
}

// Index lists the services of one extraction; each has its own file.
type Index struct {
	ArchdescribeVersion string         `json:"archdescribeVersion"`
	Services            []IndexService `json:"services"`
}

type IndexService struct {
	Name string `json:"name"`
	File string `json:"file"`
}

// Service is everything extract found in one service.
type Service struct {
	ArchdescribeVersion string       `json:"archdescribeVersion"`
	Name                string       `json:"name"`
	Language            string       `json:"language"`
	EntryPoints         []EntryPoint `json:"entryPoints"`
	Operations          []Operation  `json:"operations"`
	Unresolved          []Unresolved `json:"unresolved"`
	Flows               []Flow       `json:"flows"`
	Comments            []Comment    `json:"comments"`
	Files               []SourceFile `json:"files"`
}

type EntryPoint struct {
	ID      string         `json:"id"`
	Kind    EntryPointKind `json:"kind"`
	Method  string         `json:"method"`
	Path    string         `json:"path"`
	Handler string         `json:"handler"`
	Summary string         `json:"summary,omitempty"`
	// Origin is Declared for an entry comment. For a message, a schedule or
	// a command, Method is CONSUME, SCHEDULE or RUN and Path is the queue, the
	// schedule or the command.
	Origin   Origin   `json:"origin"`
	Location Location `json:"location"`
}

// Operation is something an entry point does. Operations of one entry point
// are listed in call order.
type Operation struct {
	EntryPoint string        `json:"entryPoint"`
	Kind       OperationKind `json:"kind"`
	Target     string        `json:"target"`
	System     string        `json:"system"`
	Payload    string        `json:"payload,omitempty"`
	Origin     Origin        `json:"origin"`
	// In is the qualified name of the function the comment of the operation
	// is in, in the file of Location. Covers is the code it is about: a whole
	// function (a wrapper, whose Target may hold {parameter}s that each call
	// fills in), or the lines of a statement.
	In     string `json:"in,omitempty"`
	Covers Span   `json:"covers"`
	// When is the condition of the branch the operation runs in, from the
	// code or a when comment, nested branches joined by " and ".
	When string `json:"when,omitempty"`
	// Link is the flow this operation continues in, set when the flows are
	// linked.
	Link     *EntryRef `json:"link,omitempty"`
	Location Location  `json:"location"`
}

// EntryRef names the entry point of a service.
type EntryRef struct {
	Service    string `json:"service"`
	EntryPoint string `json:"entryPoint"`
}

// Flow is what happens when one entry point is called: the project functions
// the walk entered and the operations it met, in execution order, with the
// arguments of each call bound.
type Flow struct {
	EntryPoint string       `json:"entryPoint"`
	Calls      []FlowCall   `json:"calls"`
	Operations []Operation  `json:"operations"`
	Unresolved []Unresolved `json:"unresolved"`
	Watched    []Watched    `json:"watched"`
}

// Watched is a call into a package the configuration watches that no comment
// covers.
type Watched struct {
	Callee   string   `json:"callee"`
	Package  string   `json:"package"`
	Location Location `json:"location"`
}

// FlowCall is a call the walk entered. Depth is 1 for a call made by the
// handler of the entry point.
type FlowCall struct {
	Callee   string   `json:"callee"`
	Target   string   `json:"target"`
	Depth    int      `json:"depth"`
	Location Location `json:"location"`
}

// Unresolved is a call extract could not bind to anything.
type Unresolved struct {
	EntryPoint string   `json:"entryPoint"`
	Reason     string   `json:"reason"`
	Location   Location `json:"location"`
}

// Comment is a parsed archdescribe comment. Location is where its opening tag
// is, In the function it is written in, and Covers the code it is about.
type Comment struct {
	Tag        string            `json:"tag"`
	Attributes map[string]string `json:"attributes,omitempty"`
	Body       string            `json:"body,omitempty"`
	In         string            `json:"in,omitempty"`
	Covers     Span              `json:"covers"`
	Location   Location          `json:"location"`
}

// Extracted is the index and the service files it lists.
type Extracted struct {
	Services []Service
}
