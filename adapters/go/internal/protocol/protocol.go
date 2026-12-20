// Adapter protocol types — GENERATED from
// schema/adapter-protocol.schema.json by
// scripts/gen-adapter-protocol.mjs. Do not edit by hand;
// regenerate after running `go run ./cmd/schemaemit`.
package protocol

const ProtocolVersion = 2

// Pos is a 1-based [line, column] pair.
type Pos [2]int

type AdapterDecl struct {
	BoundTo       string    `json:"boundTo,omitempty"`
	BoundToNested any       `json:"boundToNested,omitempty"`
	Component     bool      `json:"component,omitempty"`
	Container     string    `json:"container,omitempty"`
	Exported      bool      `json:"exported"`
	Fields        []Field   `json:"fields,omitempty"`
	Member        bool      `json:"member,omitempty"`
	Name          string    `json:"name"`
	Primitive     string    `json:"primitive"`
	PropRanges    any       `json:"propRanges,omitempty"`
	Props         any       `json:"props,omitempty"`
	Range         Range     `json:"range"`
	Tracked       *EntryRef `json:"tracked,omitempty"`
}

type AdapterReference struct {
	Chain      int    `json:"chain"`
	From       string `json:"from"`
	FromNested any    `json:"fromNested"`
	Index      int    `json:"index"`
	Range      Range  `json:"range"`
	To         string `json:"to"`
	Via        string `json:"via"`
}

type Describe struct {
	Adapter        string     `json:"adapter"`
	AdapterVersion string     `json:"adapterVersion"`
	ImmutableRoots []string   `json:"immutableRoots,omitempty"`
	Language       string     `json:"language"`
	Protocol       int        `json:"protocol"`
	Toolchain      *Toolchain `json:"toolchain"`
}

type EntryRef struct {
	Index int    `json:"index"`
	List  string `json:"list"`
}

type Field struct {
	Name     string            `json:"name"`
	Optional bool              `json:"optional,omitempty"`
	Tags     map[string]string `json:"tags,omitempty"`
	Type     string            `json:"type"`
}

type HarvestRecord struct {
	Members      []string           `json:"members,omitempty"`
	Reads        []Read             `json:"reads,omitempty"`
	Record       string             `json:"record"`
	Uncacheable  bool               `json:"uncacheable,omitempty"`
	ImportPath   string             `json:"importPath,omitempty"`
	Name         string             `json:"name,omitempty"`
	Path         string             `json:"path,omitempty"`
	ContentHash  string             `json:"contentHash,omitempty"`
	Declarations []AdapterDecl      `json:"declarations,omitempty"`
	Generated    bool               `json:"generated,omitempty"`
	Imports      []Import           `json:"imports,omitempty"`
	References   []AdapterReference `json:"references,omitempty"`
	Skipped      string             `json:"skipped,omitempty"`
	Unsupported  []Unsupported      `json:"unsupported,omitempty"`
	Detail       string             `json:"detail,omitempty"`
	ID           string             `json:"id,omitempty"`
	Range        *Range             `json:"range,omitempty"`
	Syntax       bool               `json:"syntax,omitempty"`
	Files        int                `json:"files,omitempty"`
}

type HarvestRequest struct {
	Emit     []string  `json:"emit"`
	Language string    `json:"language"`
	Op       string    `json:"op"`
	Overlays []Overlay `json:"overlays,omitempty"`
	Protocol int       `json:"protocol"`
	RepoRoot string    `json:"repoRoot"`
	Scope    []string  `json:"scope"`
	Settings any       `json:"settings"`
}

type Import struct {
	External   string `json:"external,omitempty"`
	File       string `json:"file"`
	Range      Range  `json:"range"`
	Reexport   bool   `json:"reexport,omitempty"`
	Resolved   string `json:"resolved,omitempty"`
	Specifier  string `json:"specifier"`
	TypeOnly   bool   `json:"typeOnly,omitempty"`
	Unresolved bool   `json:"unresolved,omitempty"`
}

type Overlay struct {
	Path string `json:"path"`
	Text string `json:"text"`
}

type ParseError struct {
	Message string `json:"message"`
	Range   Range  `json:"range"`
}

type ParseRecord struct {
	Errors []ParseError `json:"errors,omitempty"`
	Path   string       `json:"path,omitempty"`
	Record string       `json:"record"`
	Tree   any          `json:"tree,omitempty"`
	Files  int          `json:"files,omitempty"`
}

type ParseRequest struct {
	Files    []string `json:"files"`
	Op       string   `json:"op"`
	Protocol int      `json:"protocol"`
}

type Range struct {
	End   Pos `json:"end"`
	Start Pos `json:"start"`
}

type Read struct {
	Path   string  `json:"path"`
	SHA256 *string `json:"sha256"`
}

type SignatureRecord struct {
	Error     string `json:"error,omitempty"`
	Signature string `json:"signature,omitempty"`
}

type SignatureRequest struct {
	Column   int    `json:"column"`
	Language string `json:"language"`
	Line     int    `json:"line"`
	Op       string `json:"op"`
	Path     string `json:"path"`
	Protocol int    `json:"protocol"`
	RepoRoot string `json:"repoRoot"`
	Text     string `json:"text,omitempty"`
}

type Toolchain struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type Unsupported struct {
	Kind  string `json:"kind"`
	Range *Range `json:"range,omitempty"`
}
