// Package graph builds edges (§10), including v3.9 untracked-helper collapse,
// and renders the §18 artefacts. Only the empty graph is implemented.
package graph

import (
	"github.com/hoc/backbone/internal/ir"
	"github.com/hoc/backbone/internal/stub"
)

// EmptyMMD is graph.mmd with no vertices (§18.4): two header lines and one final LF.
func EmptyMMD() []byte {
	return []byte("flowchart LR\n%% backbone graph irVersion=" + ir.IRVersion + "\n")
}

// EmptyDOT is graph.dot with no vertices (§18.4).
func EmptyDOT() []byte {
	return []byte("digraph backbone {\n  // backbone graph irVersion=" + ir.IRVersion + "\n  rankdir=LR;\n}\n")
}

// Occurrence is one adapter reference after the kernel has classified it (§6.5, §10.4).
type Occurrence struct {
	File       string
	From       string
	FromNested []any
	To         string
	Range      ir.Range
	Via        string
	Chain      int
	Index      int
	// Helper is true when the target declaration is an untracked function,
	// method, or class (§10.4). Eligible is true when the target is a node
	// the filter keeps.
	Helper   bool
	Eligible bool
}

// Collapse walks helper bodies and returns indirect locations for node-to-node
// edges (§10.4, §10.5).
//
// TODO(§10.4): breadth-first walk with a visited set per followed occurrence.
// Helpers are pairwise distinct, so cycles terminate. Among shortest
// sequences, pick the first by comparing each hop on (file, range.start).
// Helpers are never nodes and have no edges of their own (v3.9).
// TODO(§10.5): merge indirect occurrences with direct ones on
// (from, to, kind); set derived.indirect when every location has through.
func Collapse(occs []Occurrence) ([]ir.Location, error) {
	return nil, stub.TODO("§10.4", "untracked-helper collapsed edges")
}

// Assemble merges declared and observed contributions into edges (§10.5).
//
// TODO(§10.1)–§10.6: kinds, source attribution, unresolved declared targets.
func Assemble(declared []ir.Edge, observed []ir.Location) ([]ir.Edge, error) {
	return nil, stub.TODO("§10.5", "edge assembly")
}

// Render writes graph.json, graph.mmd, and graph.dot for a non-empty IR (§18).
//
// TODO(§18.2): mermaid labels escape # then ".
// TODO(§18.3): dot labels escape \ and ".
// TODO(§18.4): a vertex or edge that cannot be rendered is omitted and becomes
// backbone/graph/render-failed.
func Render(doc ir.IR) (ir.Graph, []byte, []byte, error) {
	return ir.Graph{}, nil, nil, stub.TODO("§18", "graph rendering")
}
