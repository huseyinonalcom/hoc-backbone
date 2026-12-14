// Package config holds the Appendix A.1 configuration schema and the §4–§5
// loading stubs. Lowering, preset merge, and static evaluation are not
// implemented; the empty-configuration rule (§2.3, §4.5) is.
package config

import "encoding/json"

// JSON is any JSON value (§A.1).
type JSON = json.RawMessage

// Config is BackboneConfig (Appendix A.1). All top-level keys are optional (§4.1).
type Config struct {
	Version      *int                 `json:"version,omitempty"`
	Presets      []Preset             `json:"presets,omitempty"`
	Scan         *Scan                `json:"scan,omitempty"`
	NodeTypes    map[string]NodeType  `json:"nodeTypes,omitempty"`
	Groups       *Groups              `json:"groups,omitempty"`
	Effects      map[string][]string  `json:"effects,omitempty"`
	Directories  []DirectoryEntry     `json:"directories,omitempty"`
	Rules        []Rule               `json:"rules,omitempty"`
	Overrides    *Overrides           `json:"overrides,omitempty"`
	Commands     map[string]Command   `json:"commands,omitempty"`
	Generators   map[string]Generator `json:"generators,omitempty"`
	Ignore       []IgnoreEntry        `json:"ignore,omitempty"`
	IgnorePolicy *IgnorePolicy        `json:"ignorePolicy,omitempty"`
	Hooks        []Hook               `json:"hooks,omitempty"`
	LSP          *LSP                 `json:"lsp,omitempty"`
	Limits       *Limits              `json:"limits,omitempty"`
	Failures     *Failures            `json:"failures,omitempty"`
	Source       string               `json:"source,omitempty"`
}

// Preset is a config object with a required name (§5.1). Overrides are root-only.
type Preset struct {
	Name         string               `json:"name"`
	Version      *int                 `json:"version,omitempty"`
	Presets      []Preset             `json:"presets,omitempty"`
	Scan         *Scan                `json:"scan,omitempty"`
	NodeTypes    map[string]NodeType  `json:"nodeTypes,omitempty"`
	Groups       *Groups              `json:"groups,omitempty"`
	Effects      map[string][]string  `json:"effects,omitempty"`
	Directories  []DirectoryEntry     `json:"directories,omitempty"`
	Rules        []Rule               `json:"rules,omitempty"`
	Commands     map[string]Command   `json:"commands,omitempty"`
	Generators   map[string]Generator `json:"generators,omitempty"`
	Ignore       []IgnoreEntry        `json:"ignore,omitempty"`
	IgnorePolicy *IgnorePolicy        `json:"ignorePolicy,omitempty"`
	Hooks        []Hook               `json:"hooks,omitempty"`
	LSP          *LSP                 `json:"lsp,omitempty"`
	Limits       *Limits              `json:"limits,omitempty"`
	Failures     *Failures            `json:"failures,omitempty"`
	Source       string               `json:"source,omitempty"`
}

// Scan is the scan object (§6).
type Scan struct {
	TypeErrors string              `json:"typeErrors,omitempty"`
	Languages  map[string]Language `json:"languages,omitempty"`
}

// Language is one of ts, go, or dart (§A.1). Fields that do not apply to a
// language stay empty.
type Language struct {
	Extensions               []string        `json:"extensions,omitempty"`
	Tsconfig                 []string        `json:"tsconfig,omitempty"`
	Modules                  []string        `json:"modules,omitempty"`
	Goos                     string          `json:"goos,omitempty"`
	Goarch                   string          `json:"goarch,omitempty"`
	Cgo                      *bool           `json:"cgo,omitempty"`
	BuildTags                []string        `json:"buildTags,omitempty"`
	Constructors             []Constructor   `json:"constructors,omitempty"`
	FunctionWrappers         []Wrapper       `json:"functionWrappers,omitempty"`
	FactoryReturnTypes       []FactoryReturn `json:"factoryReturnTypes,omitempty"`
	BindNamedImplementations *bool           `json:"bindNamedImplementations,omitempty"`
	Source                   string          `json:"source,omitempty"`
}

// Constructor is a TS or Go constructor entry (§7.5, §A.1).
type Constructor struct {
	Module       string          `json:"module,omitempty"`
	Export       string          `json:"export,omitempty"`
	Package      string          `json:"package,omitempty"`
	Func         string          `json:"func,omitempty"`
	Type         string          `json:"type,omitempty"`
	NodeType     string          `json:"nodeType"`
	PropsArg     *int            `json:"propsArg,omitempty"`
	DefaultProps map[string]JSON `json:"defaultProps,omitempty"`
	Source       string          `json:"source,omitempty"`
}

// Wrapper is a functionWrappers entry (§7, R3).
type Wrapper struct {
	Module string `json:"module"`
	Export string `json:"export"`
	Source string `json:"source,omitempty"`
}

// FactoryReturn is a factoryReturnTypes entry (§A.1).
type FactoryReturn struct {
	Type     string `json:"type"`
	NodeType string `json:"nodeType"`
	Source   string `json:"source,omitempty"`
}

// Groups is the groups object (§8.7).
type Groups struct {
	IDSegments int    `json:"idSegments"`
	NodeType   string `json:"nodeType,omitempty"`
}

// NodeType is constructor-based or a primitive select (§8.1).
type NodeType struct {
	Select []string          `json:"select,omitempty"`
	Slots  *Slots            `json:"slots,omitempty"`
	Edges  map[string]string `json:"edges,omitempty"`
	Entry  bool              `json:"entry,omitempty"`
	Rules  []Rule            `json:"rules,omitempty"`
	Source string            `json:"source,omitempty"`
}

// Slots maps id, effect, and owner (§8.3).
type Slots struct {
	ID     string `json:"id,omitempty"`
	Effect string `json:"effect,omitempty"`
	Owner  string `json:"owner,omitempty"`
}

// Rule is a top-level rule or a node-type rule (§13.2). On is absent for node-type rules.
type Rule struct {
	ID        string     `json:"id"`
	On        string     `json:"on,omitempty"`
	Subject   Subject    `json:"subject,omitempty"`
	Condition Condition  `json:"condition"`
	Result    RuleResult `json:"result"`
	Source    string     `json:"source,omitempty"`
}

// Subject is a selector or a list of selectors (§13.2).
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

// RuleResult is result.message / severity / command / code (§13.2).
type RuleResult struct {
	Message  string `json:"message"`
	Severity string `json:"severity"`
	Command  string `json:"command,omitempty"`
	Code     string `json:"code,omitempty"`
}

// DirectoryEntry is a directories entry (§13.7).
type DirectoryEntry struct {
	ID            string        `json:"id"`
	Path          string        `json:"path"`
	Ignore        bool          `json:"ignore,omitempty"`
	CanContain    []string      `json:"canContain,omitempty"`
	CanNotContain []string      `json:"canNotContain,omitempty"`
	Imports       *ImportPolicy `json:"imports,omitempty"`
	Extends       bool          `json:"extends,omitempty"`
	Severity      string        `json:"severity,omitempty"`
	Message       string        `json:"message,omitempty"`
	Command       string        `json:"command,omitempty"`
	Source        string        `json:"source,omitempty"`
}

// ImportPolicy is directory imports.forbid / allow (§13.8).
type ImportPolicy struct {
	Forbid []ImportForbid `json:"forbid,omitempty"`
	Allow  []JSON         `json:"allow,omitempty"`
}

// ImportForbid is one forbid target (§A.1).
type ImportForbid struct {
	Target   string `json:"target"`
	External bool   `json:"external,omitempty"`
	Reason   string `json:"reason"`
	TypeOnly string `json:"typeOnly,omitempty"`
}

// IgnoreEntry is an ignore-list entry (§14.1).
type IgnoreEntry struct {
	ID          string       `json:"id"`
	Node        string       `json:"node,omitempty"`
	Declaration *DeclSubject `json:"declaration,omitempty"`
	File        string       `json:"file,omitempty"`
	Target      *Target      `json:"target,omitempty"`
	Rules       []string     `json:"rules"`
	EdgeTo      string       `json:"edgeTo,omitempty"`
	Reason      string       `json:"reason"`
	Owner       string       `json:"owner,omitempty"`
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

// IgnorePolicy is ignorePolicy (§14.3).
type IgnorePolicy struct {
	Forbid []string `json:"forbid,omitempty"`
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

// Command is a fix command (§21). Kind selects which other fields apply.
type Command struct {
	Kind       string   `json:"kind"`
	Builtin    string   `json:"builtin,omitempty"`
	Run        []string `json:"run,omitempty"`
	LSPCommand string   `json:"lspCommand,omitempty"`
	Title      string   `json:"title,omitempty"`
	Source     string   `json:"source,omitempty"`
}

// Generator is a code generator (§20.2).
type Generator struct {
	Kind          string   `json:"kind"`
	Select        []string `json:"select,omitempty"`
	GroupBy       string   `json:"groupBy,omitempty"`
	Run           []string `json:"run,omitempty"`
	Inputs        *Inputs  `json:"inputs,omitempty"`
	Timeout       *int     `json:"timeout,omitempty"`
	Output        Output   `json:"output"`
	SkipWhenEmpty bool     `json:"skipWhenEmpty,omitempty"`
	Trigger       string   `json:"trigger,omitempty"`
	Freshness     string   `json:"freshness,omitempty"`
	Unchecked     bool     `json:"unchecked,omitempty"`
	FeedsHarvest  bool     `json:"feedsHarvest,omitempty"`
	Cache         *bool    `json:"cache,omitempty"`
	Source        string   `json:"source,omitempty"`
}

// Inputs is generator.inputs (§20.2).
type Inputs struct {
	Files []string `json:"files,omitempty"`
	Env   []string `json:"env,omitempty"`
}

// Output is generator.output (§20.2).
type Output struct {
	Path    string   `json:"path,omitempty"`
	Dir     string   `json:"dir,omitempty"`
	Targets []string `json:"targets,omitempty"`
	Header  string   `json:"header,omitempty"`
	Format  string   `json:"format,omitempty"`
}

// Overrides is the root-only overrides object (§5.5).
type Overrides struct {
	Rules      map[string]string       `json:"rules,omitempty"`
	Hooks      map[string]HookOverride `json:"hooks,omitempty"`
	Generators map[string]string       `json:"generators,omitempty"`
}

// HookOverride is "off" or a partial hook (§5.5). Off is true when the JSON is the string "off".
type HookOverride struct {
	Off       bool
	Timeout   *int              `json:"timeout,omitempty"`
	OnTimeout string            `json:"onTimeout,omitempty"`
	RunIn     string            `json:"runIn,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
}

// UnmarshalJSON accepts "off" or an object.
func (h *HookOverride) UnmarshalJSON(b []byte) error {
	if string(b) == `"off"` {
		h.Off = true
		return nil
	}
	type alias HookOverride
	var a alias
	if err := json.Unmarshal(b, &a); err != nil {
		return err
	}
	*h = HookOverride(a)
	return nil
}

// MarshalJSON writes "off" or the object.
func (h HookOverride) MarshalJSON() ([]byte, error) {
	if h.Off {
		return []byte(`"off"`), nil
	}
	type alias HookOverride
	return json.Marshal(alias(h))
}
