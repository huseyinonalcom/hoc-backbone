// Package config holds the Appendix A.1 configuration schema and the
// §4–§5 loading and lowering implementation.
package config

import "encoding/json"

// JSON is any JSON value (§A.1).
type JSON = json.RawMessage

// Config is BackboneConfig (Appendix A.1) in lowered form: NodeTypes is
// the flattened leaf map keyed by leaf name (§5.1). All top-level keys
// are optional (§4.1).
type Config struct {
	Version     *int                    `json:"version,omitempty"`
	NodeTypes   map[string]NodeTypeLeaf `json:"nodeTypes,omitempty"`
	Directories []DirectoryEntry        `json:"directories,omitempty"`
	Rules       []Rule                  `json:"rules,omitempty"`
	Ignore      []IgnoreEntry           `json:"ignore,omitempty"`
	Hooks       []Hook                  `json:"hooks,omitempty"`
	LSP         *LSP                    `json:"lsp,omitempty"`
	Limits      *Limits                 `json:"limits,omitempty"`
	Failures    *Failures               `json:"failures,omitempty"`
}

// NodeTypeLeaf is one flattened node type (§5.1, §8.1): a tracked type
// signature, or a "languagePrimitives.…" primitive selector.
type NodeTypeLeaf struct {
	Type   string `json:"type"`
	Source string `json:"source,omitempty"`
}

// Rule is a top-level rule (§13).
type Rule struct {
	ID        string     `json:"id"`
	On        string     `json:"on,omitempty"`
	Subject   *Subject   `json:"subject,omitempty"`
	Condition Condition  `json:"condition"`
	Result    RuleResult `json:"result"`
	Source    string     `json:"source,omitempty"`
}

// Subject is a selector or a list of selectors (§13.2). Type objects and
// subtree references are expanded to selector strings during lowering
// (§5.2), so after lowering only strings remain.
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

// Condition is the rule condition (§13.3).
type Condition struct {
	CanCall          []string   `json:"canCall,omitempty"`
	CanNotCall       []string   `json:"canNotCall,omitempty"`
	CanBeCalledBy    []string   `json:"canBeCalledBy,omitempty"`
	CanNotBeCalledBy []string   `json:"canNotBeCalledBy,omitempty"`
	Where            *Predicate `json:"where,omitempty"`
	Edges            []string   `json:"edges,omitempty"`
	Source           string     `json:"source,omitempty"`
}

// Predicate is a comparison or a boolean combination (§13.5).
type Predicate struct {
	Operand string      `json:"operand,omitempty"`
	Op      string      `json:"op,omitempty"`
	Value   JSON        `json:"value,omitempty"`
	AllOf   []Predicate `json:"allOf,omitempty"`
	AnyOf   []Predicate `json:"anyOf,omitempty"`
	Not     *Predicate  `json:"not,omitempty"`
}

// RuleResult is result.message / severity / code (§13.2).
type RuleResult struct {
	Message  string `json:"message"`
	Severity string `json:"severity"`
	Code     string `json:"code,omitempty"`
}

// DirectoryEntry is a directories entry (§13.7): containment only.
type DirectoryEntry struct {
	ID            string   `json:"id"`
	Path          string   `json:"path"`
	Ignore        bool     `json:"ignore,omitempty"`
	CanContain    []string `json:"canContain,omitempty"`
	CanNotContain []string `json:"canNotContain,omitempty"`
	// Languages declares which languages live under this entry.
	// The kernel groups scanned filepaths by these languages and
	// hands the groups to the adapter bridge (§6.1–§6.4). Empty
	// means: fall back to each file's extension language.
	Languages []string `json:"languages,omitempty"`
	Source    string   `json:"source,omitempty"`
}

// IgnoreEntry is an ignore-list entry (§14.1).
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

// DeclSubject is ignore.declaration (§14.1).
type DeclSubject struct {
	File string `json:"file"`
	Name string `json:"name"`
}

// Target is a free-form subject target (§17).
type Target struct {
	Kind string `json:"kind"`
	Key  string `json:"key,omitempty"`
}

// Hook is a configured hook (§19.2).
type Hook struct {
	Name      string            `json:"name"`
	Command   []string          `json:"command"`
	Timeout   *int              `json:"timeout,omitempty"`
	OnTimeout string            `json:"onTimeout,omitempty"`
	RunIn     string            `json:"runIn,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
	Source    string            `json:"source,omitempty"`
}

// LSP is the lsp object (§22.3).
type LSP struct {
	GraphDiagnostics string `json:"graphDiagnostics,omitempty"`
	ShowSuppressed   bool   `json:"showSuppressed,omitempty"`
}

// Limits is the limits object (§19.9).
type Limits struct {
	TagBytesPerTarget *int `json:"tagBytesPerTarget,omitempty"`
	TagBytesPerHook   *int `json:"tagBytesPerHook,omitempty"`
	ControlLineBytes  *int `json:"controlLineBytes,omitempty"`
	AdapterTimeout    *int `json:"adapterTimeout,omitempty"`
}

// Failures is failures.brokenCode / kernelFault (§15.6).
type Failures struct {
	BrokenCode  string `json:"brokenCode,omitempty"`
	KernelFault string `json:"kernelFault,omitempty"`
}
