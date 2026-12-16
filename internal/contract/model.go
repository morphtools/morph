// Package contract describes the private exchange format between the scanner and emitters.
package contract

type Location struct {
	Source string `json:"source"` // App-relative slash path.
	Line   int    `json:"line"`
	Column int    `json:"column"`
}

type Diagnostic struct {
	Location
	Code    string `json:"code"`
	Message string `json:"message"`
	Fix     string `json:"fix"`
}

type Operation struct {
	Location
	Name   string `json:"name"` // posts.byId
	Method string `json:"method"`
	Path   string `json:"path"` // /api/posts/[id]
	// Competitors are the routes that Next.js serves some URLs of Path with, in the order in which
	// Next.js tries them, see contract.Competitors. The client rejects a call with such a URL.
	Competitors []string `json:"competitors,omitempty"`
	Symbol      string   `json:"symbol"`
	Package     string   `json:"package"`
	Doc         string   `json:"doc,omitempty"`
	Context     bool     `json:"context,omitempty"`
	Params      []Param  `json:"-"` // Dynamic segments for a generated PathParams.
	Middleware  bool     `json:"middleware,omitempty"`
	Input       *Type    `json:"input,omitempty"`
	Output      Type     `json:"output"`
}

// Named models are expanded inline. Identity is the unique Go package path plus type name.
type Type struct {
	OperationLocal bool     `json:"-"`    // Conventional input or result owned by one operation.
	Declaration    Location `json:"-"`    // Go type declaration of a named model, if known.
	Kind           string   `json:"kind"` // Go scalar spelling (int is int64, uint is uint64), time, struct, slice, array or enum
	Name           string   `json:"name,omitempty"`
	Identity       string   `json:"identity,omitempty"`
	Nullable       bool     `json:"nullable,omitempty"`
	Codec          string   `json:"codec,omitempty"` // bigint or date
	Text           bool     `json:"text,omitempty"`  // A full-range integer (JSON string option or URL bigint).
	Fields         []Field  `json:"fields,omitempty"`
	Elem           *Type    `json:"elem,omitempty"`
	Length         int      `json:"length,omitempty"`
	Values         []string `json:"values,omitempty"`
}

type Field struct {
	Name     string `json:"name"`
	Source   string `json:"source"`             // path, query or json
	Optional bool   `json:"optional,omitempty"` // Optional pointers are not nullable.
	Type     Type   `json:"type"`
	// MinItems is 2 on a catch-all path field when a [name] route next to the catch-all takes
	// every URL with one item. The TypeScript type then needs two or more items, or none when the
	// catch-all is optional. Competitors of the operation has the routes.
	MinItems int `json:"-"`
}

// SourceEdit is an identifier-only edit to an existing application source.
type SourceEdit struct {
	Path          string
	Before, After []byte
}
