// Package ir is the Appendix A.2 document and the related artifact shapes
// (A.3 evaluation, A.4 crash, A.5 graph). Canonical bytes are produced by
// internal/canon (§11.2).
package ir

import "github.com/huseyinonalcom/hoc-backbone/protocol"

// IRVersion is the only major this kernel writes (§11.3).
const IRVersion = "1.0"

// Pos is a 1-based [line, column] counted in Unicode code points (§1).
// Canonical definition lives in the shared protocol module.
type Pos = protocol.Pos

// Range is a half-open position range (§1).
type Range = protocol.Range

// IR is the canonical description of a scan set (§11.3).
type IR struct {
	IRVersion  string      `json:"irVersion"`
	ConfigHash string      `json:"configHash"`
	Files      []FileEntry `json:"files"`
	Nodes      []Node      `json:"nodes"`
	Edges      []Edge      `json:"edges"`
	Imports    []Import    `json:"imports"`
	Packages   []Package   `json:"packages,omitempty"`
	Tags       Tags        `json:"tags,omitempty"`
	Derived    RepoDerived `json:"derived"`
	Errors     []DocError  `json:"errors,omitempty"`
	Meta       Meta        `json:"meta"`
}

// Tags are hook namespaces on an element (§19.6).
type Tags map[string]any

// Meta is the non-canonical meta object (§11.12).
type Meta struct {
	Kernel   Kernel        `json:"kernel"`
	Adapters []AdapterInfo `json:"adapters"`
	RunID    string        `json:"runId"`
	Stage    string        `json:"stage"`
}

// Kernel is meta.kernel.
type Kernel struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// AdapterInfo records one adapter whose --describe succeeded (§6.4, §11.12).
type AdapterInfo struct {
	Language       string     `json:"language"`
	Adapter        string     `json:"adapter"`
	AdapterVersion string     `json:"adapterVersion"`
	Protocol       int        `json:"protocol"`
	Toolchain      *Toolchain `json:"toolchain,omitempty"`
}

// Toolchain is the adapter's native tool (§6.4).
type Toolchain struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// FileEntry is one scanned file (§11.4).
type FileEntry struct {
	Path         string        `json:"path"`
	Language     string        `json:"language"`
	ContentHash  string        `json:"contentHash"`
	Declarations []Declaration `json:"declarations,omitempty"`
	Generated    bool          `json:"generated,omitempty"`
	Skipped      string        `json:"skipped,omitempty"`
	Unsupported  []Unsupported `json:"unsupported,omitempty"`
	Errors       []ErrorEntry  `json:"errors,omitempty"`
	Tags         Tags          `json:"tags,omitempty"`
	Derived      FileDerived   `json:"derived"`
}

// Unsupported is an adapter-defined unsupported construct (§6.7).
type Unsupported = protocol.Unsupported

// ErrorEntry is a file-level broken-code or kernel-fault entry (§11.11).
type ErrorEntry struct {
	Class  string `json:"class"`
	ID     string `json:"id"`
	Syntax bool   `json:"syntax,omitempty"`
	Range  *Range `json:"range,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// DocError is a document-level error entry (§11.11).
type DocError struct {
	Class  string `json:"class"`
	ID     string `json:"id"`
	File   string `json:"file,omitempty"`
	Syntax bool   `json:"syntax,omitempty"`
	Range  *Range `json:"range,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// Declaration is one declaration (§11.5).
type Declaration struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Primitive  string `json:"primitive"`
	Exported   bool   `json:"exported"`
	Range      Range  `json:"range"`
	Member     bool   `json:"member,omitempty"`
	Container  string `json:"container,omitempty"`
	Component  bool   `json:"component,omitempty"`
	BackboneID string `json:"backboneId,omitempty"`
	Tags       Tags   `json:"tags,omitempty"`
}

// Node is a tracked node (§11.6). BackboneID is the kernel-generated
// structural id (§8.5); there is no authored id, owner, or group.
type Node struct {
	BackboneID string      `json:"backbone-id"`
	Type       string      `json:"type"`
	File       string      `json:"file"`
	Range      Range       `json:"range"`
	Props      any         `json:"props,omitempty"`
	Tags       Tags        `json:"tags,omitempty"`
	Derived    NodeDerived `json:"derived"`
}

// NodeDerived is the node fact set (§12). Applicable facts are always
// present, including false and 0 (§11.2).
type NodeDerived struct {
	Callers   Callers `json:"callers"`
	Callees   LinkIDs `json:"callees"`
	CallDepth int     `json:"callDepth"`
	InCycle   bool    `json:"inCycle"`
	CycleID   string  `json:"cycleId,omitempty"`
}

// Callers is callers.count / ids (§12).
type Callers struct {
	Count int      `json:"count"`
	IDs   []string `json:"ids"`
}

// LinkIDs is callees.count / ids (§12).
type LinkIDs struct {
	Count int      `json:"count"`
	IDs   []string `json:"ids"`
}

// Edge is a directed relation (§11.7): kind call or contains (§10.1).
type Edge struct {
	From      string      `json:"from"`
	To        string      `json:"to"`
	Kind      string      `json:"kind"`
	Sources   []string    `json:"sources"`
	Locations []Location  `json:"locations"`
	Tags      Tags        `json:"tags,omitempty"`
	Derived   EdgeDerived `json:"derived"`
}

// Location is one edge contribution (§10.5). Through is set on indirect
// occurrences that collapsed through untracked helpers (§10.4).
type Location struct {
	File    string `json:"file"`
	Range   Range  `json:"range"`
	Via     string `json:"via"`
	Through []Hop  `json:"through,omitempty"`
}

// Hop is one helper step on an indirect location (§10.4).
type Hop struct {
	Declaration string `json:"declaration"`
	Range       Range  `json:"range"`
}

// EdgeDerived holds edge facts (§12). Indirect is present on edges
// with a through location and true exactly when every location has
// one: the edge was reached only through helpers (§10.5).
type EdgeDerived struct {
	Unresolved bool  `json:"unresolved"`
	Indirect   *bool `json:"indirect,omitempty"`
}

// Import is one import or re-export (§11.8).
// Import is one file-record import (§6.5); canonical definition in protocol.
type Import = protocol.Import

// Package is one package directory (§11.9).
type Package struct {
	Path       string         `json:"path"`
	ImportPath string         `json:"importPath,omitempty"`
	Name       string         `json:"name,omitempty"`
	Derived    PackageDerived `json:"derived"`
}

// PackageDerived is package.derived (§12).
type PackageDerived struct {
	NodeCount   int            `json:"nodeCount"`
	NodesByType map[string]int `json:"nodesByType,omitempty"`
}

// FileDerived is file.derived (§12).
type FileDerived struct {
	NodeCount    int            `json:"nodeCount"`
	NodesByType  map[string]int `json:"nodesByType,omitempty"`
	Covered      bool           `json:"covered"`
	HarvestError bool           `json:"harvestError"`
	BrokenCode   bool           `json:"brokenCode"`
	KernelFault  bool           `json:"kernelFault"`
}

// RepoDerived is the repo-level fact set (§12). An empty IR holds zero
// counts (§11.3).
type RepoDerived struct {
	BrokenCodeCount   int `json:"brokenCodeCount"`
	HarvestErrorCount int `json:"harvestErrorCount"`
	KernelFaultCount  int `json:"kernelFaultCount"`
}
