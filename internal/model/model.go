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

const (
	Detected Origin = "detected"
	Declared Origin = "declared"
)

type EntryPointKind string

const HTTP EntryPointKind = "http"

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
	// Hidden is true when the framework leaves the entry point out of the
	// service's published API description.
	Hidden   bool     `json:"hidden,omitempty"`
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
	Location   Location      `json:"location"`
}

// Unresolved is a call extract could not bind to anything.
type Unresolved struct {
	EntryPoint string   `json:"entryPoint"`
	Reason     string   `json:"reason"`
	Location   Location `json:"location"`
}

// Comment is a parsed archdescribe comment.
type Comment struct {
	Tag        string            `json:"tag"`
	Attributes map[string]string `json:"attributes,omitempty"`
	Body       string            `json:"body,omitempty"`
	Location   Location          `json:"location"`
}

// Extracted is the index and the service files it lists.
type Extracted struct {
	Services []Service
}
