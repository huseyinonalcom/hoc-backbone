// Package protocol holds the kernel's version-2 adapter protocol
// types. It is a leaf module with no dependencies; kernel types in
// internal/ir and internal/adapterclient alias these. The schema in
// schema/adapter-protocol.schema.json is emitted from these types, and
// the adapters' own protocol types (Go, TS, Dart) are generated from
// that schema by scripts/gen-adapter-protocol.mjs.
package protocol

// ProtocolVersion is the only protocol major spoken.
const ProtocolVersion = 2

// Pos is a 1-based [line, column] counted in Unicode code points.
type Pos [2]int

// Range is a half-open position range.
type Range struct {
	Start Pos `json:"start"`
	End   Pos `json:"end"`
}

// Import is one file-record import.
type Import struct {
	File       string `json:"file"`
	Range      Range  `json:"range"`
	Specifier  string `json:"specifier"`
	Resolved   string `json:"resolved,omitempty"`
	External   string `json:"external,omitempty"`
	Unresolved bool   `json:"unresolved,omitempty"`
	TypeOnly   bool   `json:"typeOnly,omitempty"`
	Reexport   bool   `json:"reexport,omitempty"`
}

// Unsupported is an adapter-defined unsupported construct.
type Unsupported struct {
	Kind  string `json:"kind"`
	Range *Range `json:"range,omitempty"`
}

// Describe is the JSON object printed by `backbone-adapter-<lang> --describe`.
type Describe struct {
	Adapter        string     `json:"adapter"`
	AdapterVersion string     `json:"adapterVersion"`
	Protocol       int        `json:"protocol"`
	Language       string     `json:"language"`
	Toolchain      *Toolchain `json:"toolchain"`
	ImmutableRoots []string   `json:"immutableRoots,omitempty"`
}

// Toolchain is describe.toolchain. Null when the adapter cannot find it.
type Toolchain struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// HarvestRequest is the harvest stdin document.
type HarvestRequest struct {
	Protocol int       `json:"protocol"`
	Op       string    `json:"op"`
	RepoRoot string    `json:"repoRoot"`
	Language string    `json:"language"`
	Scope    []string  `json:"scope"`
	Emit     []string  `json:"emit"`
	Settings any       `json:"settings"`
	Overlays []Overlay `json:"overlays,omitempty"`
}

// Overlay is an unsaved LSP buffer.
type Overlay struct {
	Path string `json:"path"`
	Text string `json:"text"`
}

// HarvestRecord is one NDJSON stdout object. Record discriminates the shape.
type HarvestRecord struct {
	Record       string             `json:"record"`
	Path         string             `json:"path,omitempty"`
	ImportPath   string             `json:"importPath,omitempty"`
	Name         string             `json:"name,omitempty"`
	ContentHash  string             `json:"contentHash,omitempty"`
	Generated    bool               `json:"generated,omitempty"`
	Skipped      string             `json:"skipped,omitempty"`
	Declarations []AdapterDecl      `json:"declarations,omitempty"`
	References   []AdapterReference `json:"references,omitempty"`
	Imports      []Import           `json:"imports,omitempty"`
	Unsupported  []Unsupported      `json:"unsupported,omitempty"`
	Members      []string           `json:"members,omitempty"`
	Reads        []Read             `json:"reads,omitempty"`
	Uncacheable  bool               `json:"uncacheable,omitempty"`
	ID           string             `json:"id,omitempty"`
	Range        *Range             `json:"range,omitempty"`
	Syntax       bool               `json:"syntax,omitempty"`
	Detail       string             `json:"detail,omitempty"`
	Files        int                `json:"files,omitempty"`
}

// AdapterDecl is a file-record declaration.
type AdapterDecl struct {
	Name          string    `json:"name"`
	Primitive     string    `json:"primitive"`
	Exported      bool      `json:"exported"`
	Range         Range     `json:"range"`
	Member        bool      `json:"member,omitempty"`
	Container     string    `json:"container,omitempty"`
	Component     bool      `json:"component,omitempty"`
	Tracked       *EntryRef `json:"tracked,omitempty"`
	Props         any       `json:"props,omitempty"`
	PropRanges    any       `json:"propRanges,omitempty"`
	BoundTo       string    `json:"boundTo,omitempty"`
	BoundToNested any       `json:"boundToNested,omitempty"`
	Fields        []Field   `json:"fields,omitempty"`
}

// Field is one data field of a type declaration: a Go struct
// field, a TS property signature, or a Dart instance field.
type Field struct {
	Name     string            `json:"name"`
	Type     string            `json:"type"`
	Optional bool              `json:"optional,omitempty"`
	Tags     map[string]string `json:"tags,omitempty"`
}

// AdapterReference is one occurrence.
type AdapterReference struct {
	From       string `json:"from"`
	FromNested any    `json:"fromNested"`
	To         string `json:"to"`
	Range      Range  `json:"range"`
	Via        string `json:"via"`
	Chain      int    `json:"chain"`
	Index      int    `json:"index"`
}

// Read is one unit read-set entry.
type Read struct {
	Path   string  `json:"path"`
	SHA256 *string `json:"sha256"`
}

// EntryRef indexes a trackedTypes settings entry.
type EntryRef struct {
	List  string `json:"list"`
	Index int    `json:"index"`
}

// ParseRequest is the TS parse operation.
type ParseRequest struct {
	Protocol int      `json:"protocol"`
	Op       string   `json:"op"`
	Files    []string `json:"files"`
}

// ParseRecord is one parse NDJSON object.
type ParseRecord struct {
	Record string       `json:"record"`
	Path   string       `json:"path,omitempty"`
	Tree   any          `json:"tree,omitempty"`
	Errors []ParseError `json:"errors,omitempty"`
	Files  int          `json:"files,omitempty"`
}

// ParseError is a syntax error from the parse operation.
type ParseError struct {
	Range   Range  `json:"range"`
	Message string `json:"message"`
}

// SignatureRequest is the signatureAt stdin document: resolve
// the tracked-type signature of the trackable function at
// one position. Line and Column are 1-based, counted in Unicode
// code points. Text, when non-empty, is the editor overlay for
// Path; empty reads the file from disk.
type SignatureRequest struct {
	Protocol int    `json:"protocol"`
	Op       string `json:"op"`
	RepoRoot string `json:"repoRoot"`
	Language string `json:"language"`
	Path     string `json:"path"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
	Text     string `json:"text,omitempty"`
}

// SignatureRecord is the one-line signatureAt stdout response.
// Exactly one of Signature and Error is set.
type SignatureRecord struct {
	Signature string `json:"signature,omitempty"`
	Error     string `json:"error,omitempty"`
}
