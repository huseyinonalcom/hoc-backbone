// Package config holds the configuration types: the lowered
// BackboneConfig and the outcome of loading it.
package config

import "encoding/json"

// JSON is any JSON value.
type JSON = json.RawMessage

// Config is BackboneConfig in lowered form: NodeTypes is
// the flattened leaf map keyed by leaf name. All top-level keys
// are optional.
type Config struct {
	Version     *int                    `json:"version,omitempty"`
	NodeTypes   map[string]NodeTypeLeaf `json:"nodeTypes,omitempty"`
	Directories []DirectoryEntry        `json:"directories,omitempty"`
	Rules       []Rule                  `json:"rules,omitempty"`
	Ignore      []IgnoreEntry           `json:"ignore,omitempty"`
	LSP         *LSP                    `json:"lsp,omitempty"`
	Limits      *Limits                 `json:"limits,omitempty"`
	Failures    *Failures               `json:"failures,omitempty"`
	Codegen     *Codegen                `json:"codegen,omitempty"`
}

// Codegen is the codegen object.
type Codegen struct {
	GlobalConfig *CodegenGlobal `json:"globalConfig,omitempty"`
	Generators   []Generator    `json:"generators,omitempty"`
}

// CodegenGlobal holds defaults for every generator.
type CodegenGlobal struct {
	TokenShape *TokenShape `json:"tokenShape,omitempty"`
}

// TokenShape is the delimiter pair around tags in templates and
// output paths.
type TokenShape struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// Generator renders one template per subject node.
type Generator struct {
	ID         string           `json:"id"`
	Subject    *Subject         `json:"subject,omitempty"`
	Where      *Predicate       `json:"where,omitempty"`
	Template   string           `json:"template"`
	Output     string           `json:"output"`
	TokenShape *TokenShape      `json:"tokenShape,omitempty"`
	Fill       *FillMarkers     `json:"fill,omitempty"`
	Unfilled   *Predicate       `json:"unfilled,omitempty"`
	Tokens     map[string]Token `json:"tokens,omitempty"`
	Severity   string           `json:"severity,omitempty"`
	Source     string           `json:"source,omitempty"`
}

// FillMarkers wrap a fill region in the output.
type FillMarkers struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// Token is a named value: a path, or a path with formatting.
type Token struct {
	Path      string  `json:"path"`
	Join      *string `json:"join,omitempty"`
	Empty     *string `json:"empty,omitempty"`
	Transform string  `json:"transform,omitempty"`
	short     bool
}

// UnmarshalJSON accepts a path string or a token object.
func (t *Token) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		t.short = true
		return json.Unmarshal(b, &t.Path)
	}
	type plain Token
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*t = Token(p)
	return nil
}

// MarshalJSON writes the form that was stored.
func (t Token) MarshalJSON() ([]byte, error) {
	if t.short {
		return json.Marshal(t.Path)
	}
	type plain Token
	return json.Marshal(plain(t))
}

// NodeTypeLeaf is one flattened node type: a tracked type
// signature, or a "languagePrimitives.…" primitive selector.
type NodeTypeLeaf struct {
	Type   string `json:"type"`
	Source string `json:"source,omitempty"`
}

// Rule is a top-level rule.
type Rule struct {
	ID        string     `json:"id"`
	On        string     `json:"on,omitempty"`
	Subject   *Subject   `json:"subject,omitempty"`
	Condition Condition  `json:"condition"`
	Result    RuleResult `json:"result"`
	Source    string     `json:"source,omitempty"`
}

// Subject is a selector or a list of selectors. Type objects and
// subtree references are expanded to selector strings during lowering,
// so after lowering only strings remain.
type Subject struct {
	One  string
	Many []string
}

// UnmarshalJSON accepts a string or an array of strings.
func (s *Subject) UnmarshalJSON(b []byte) error {
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	if b[0] == '"' {
		return json.Unmarshal(b, &s.One)
	}
	return json.Unmarshal(b, &s.Many)
}

// MarshalJSON writes the form that was stored.
func (s Subject) MarshalJSON() ([]byte, error) {
	if s.Many != nil {
		return json.Marshal(s.Many)
	}
	if s.One == "" && s.Many == nil {
		return []byte("null"), nil
	}
	return json.Marshal(s.One)
}

// Condition is the rule condition.
type Condition struct {
	CanCall          []string   `json:"canCall,omitempty"`
	CanNotCall       []string   `json:"canNotCall,omitempty"`
	CanBeCalledBy    []string   `json:"canBeCalledBy,omitempty"`
	CanNotBeCalledBy []string   `json:"canNotBeCalledBy,omitempty"`
	Where            *Predicate `json:"where,omitempty"`
	Edges            []string   `json:"edges,omitempty"`
	Source           string     `json:"source,omitempty"`
}

// Predicate is a comparison or a boolean combination.
type Predicate struct {
	Operand string      `json:"operand,omitempty"`
	Op      string      `json:"op,omitempty"`
	Value   JSON        `json:"value,omitempty"`
	AllOf   []Predicate `json:"allOf,omitempty"`
	AnyOf   []Predicate `json:"anyOf,omitempty"`
	Not     *Predicate  `json:"not,omitempty"`
}

// RuleResult is result.message / severity / code.
type RuleResult struct {
	Message  string `json:"message"`
	Severity string `json:"severity,omitempty"`
	Code     string `json:"code,omitempty"`
}

// DirectoryEntry is a directories entry: containment only.
type DirectoryEntry struct {
	ID            string   `json:"id"`
	Path          string   `json:"path"`
	Ignore        bool     `json:"ignore,omitempty"`
	CanContain    []string `json:"canContain,omitempty"`
	CanNotContain []string `json:"canNotContain,omitempty"`
	// Languages declares which languages live under this entry.
	// The kernel groups scanned filepaths by these languages and
	// hands the groups to the adapter bridge. Empty
	// means: fall back to each file's extension language.
	Languages []string `json:"languages,omitempty"`
	Source    string   `json:"source,omitempty"`
}

// IgnoreEntry is an ignore-list entry.
type IgnoreEntry struct {
	ID          string       `json:"id"`
	Declaration *DeclSubject `json:"declaration,omitempty"`
	File        string       `json:"file,omitempty"`
	Target      *Target      `json:"target,omitempty"`
	Rules       []string     `json:"rules"`
	EdgeTo      string       `json:"edgeTo,omitempty"`
	Reason      string       `json:"reason"`
	DowngradeTo string       `json:"downgradeTo,omitempty"`
	Source      string       `json:"source,omitempty"`
}

// DeclSubject is ignore.declaration.
type DeclSubject struct {
	File string `json:"file"`
	Name string `json:"name"`
}

// Target is a free-form subject target.
type Target struct {
	Kind string `json:"kind"`
	Key  string `json:"key,omitempty"`
}

// LSP is the lsp object.
type LSP struct {
	GraphDiagnostics string `json:"graphDiagnostics,omitempty"`
	ShowSuppressed   bool   `json:"showSuppressed,omitempty"`
}

// Limits is the limits object. AdapterTimeout is in seconds.
type Limits struct {
	AdapterTimeout *int `json:"adapterTimeout,omitempty"`
}

// Failures is failures.brokenCode / kernelFault.
type Failures struct {
	BrokenCode  string `json:"brokenCode,omitempty"`
	KernelFault string `json:"kernelFault,omitempty"`
}

// FileName is the only supported config file name.
const FileName = "backbone.config.mts"

// LoadResult is the outcome of S1.
type LoadResult struct {
	// Empty is true when the configuration is empty.
	Empty bool
	// Exists is true when backbone.config.mts is on disk.
	Exists bool
	// Bytes are the file contents when Exists.
	Bytes []byte
	// Lowered is the lowered configuration. Nil only on the template
	// fast path (Bytes then hold an exact template).
	Lowered *Lowered
}

// Warning is a non-fatal lowering diagnostic.
type Warning struct {
	ID      string
	Message string
	Key     string
}

// Lowered is the result lowering.
type Lowered struct {
	Config     *Config
	Modules    []ModuleInfo
	Warnings   []Warning
	RootSource string // source id of the root module
}

// ModuleInfo is one evaluated config module.
type ModuleInfo struct {
	Source string // source id
	SHA256 string // hex of the file bytes
	Path   string // real filesystem path
}

// UntypedTemplate is the exact template used when package "backbone" does not resolve.
const UntypedTemplate = "export default {};\n"

// TypedTemplate is the exact template used when package "hoc-backbone" resolves.
const TypedTemplate = "import type { BackboneConfig } from \"hoc-backbone\";\n\nexport default {} satisfies BackboneConfig;\n"
