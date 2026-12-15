package graph

import (
	"sort"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/ir"
)

// vertexWork is one graph vertex before naming.
type vertexWork struct {
	id    string
	kind  string
	label string
	file  string
	class string // error vertices only
	node  *ir.Node
}

// buildVertices returns vertices sorted by id (string order, §18).
func buildVertices(doc ir.IR) []vertexWork {
	var verts []vertexWork
	for i := range doc.Nodes {
		n := &doc.Nodes[i]
		verts = append(verts, vertexWork{id: n.BackboneID, kind: n.Type, label: n.BackboneID, file: n.File, node: n})
	}
	for _, f := range doc.Files {
		if len(f.Errors) == 0 {
			continue
		}
		class := "code"
		for _, e := range f.Errors {
			if e.Class == "kernel" {
				class = "kernel"
				break
			}
		}
		verts = append(verts, vertexWork{id: "error:" + f.Path, kind: "error", label: f.Path, file: f.Path, class: class})
	}
	sort.Slice(verts, func(i, j int) bool { return ir.StringLess(verts[i].id, verts[j].id) })
	return verts
}

// resolvedEdges returns resolved edges sorted by (from, to, kind) (§18).
func resolvedEdges(doc ir.IR) []ir.Edge {
	var out []ir.Edge
	nodes := map[string]bool{}
	for _, n := range doc.Nodes {
		nodes[n.BackboneID] = true
	}
	for _, e := range doc.Edges {
		if e.Derived.Unresolved || !nodes[e.From] || !nodes[e.To] {
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].From != out[j].From {
			return ir.StringLess(out[i].From, out[j].From)
		}
		if out[i].To != out[j].To {
			return ir.StringLess(out[i].To, out[j].To)
		}
		return ir.StringLess(out[i].Kind, out[j].Kind)
	})
	return out
}

// docErrors returns graph errors from document-level entries (§18.1),
// sorted as document errors in §11.13: (file, range.start, class, id)
// with absent values first. The range participates in the sort only;
// the emitted GraphError shape is {class, id, file?}.
func docErrors(doc ir.IR) []ir.GraphError {
	sorted := append([]ir.DocError(nil), doc.Errors...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if a.File != b.File {
			if a.File == "" {
				return true
			}
			if b.File == "" {
				return false
			}
			return ir.StringLess(a.File, b.File)
		}
		if c := compareRangeStartOpt(a.Range, b.Range); c != 0 {
			return c < 0
		}
		if a.Class != b.Class {
			return ir.StringLess(a.Class, b.Class)
		}
		return ir.StringLess(a.ID, b.ID)
	})
	out := make([]ir.GraphError, 0, len(sorted))
	for _, e := range sorted {
		out = append(out, ir.GraphError{Class: e.Class, ID: e.ID, File: e.File})
	}
	return out
}

func compareRangeStartOpt(a, b *ir.Range) int {
	if a == nil && b == nil {
		return 0
	}
	if a == nil {
		return -1
	}
	if b == nil {
		return 1
	}
	if a.Start[0] != b.Start[0] {
		if a.Start[0] < b.Start[0] {
			return -1
		}
		return 1
	}
	if a.Start[1] != b.Start[1] {
		if a.Start[1] < b.Start[1] {
			return -1
		}
		return 1
	}
	return 0
}

func hasObserved(e ir.Edge) bool {
	for _, s := range e.Sources {
		if s == "observed" {
			return true
		}
	}
	return false
}

func escapeMMD(s string) string {
	s = strings.ReplaceAll(s, "#", "#35;")
	s = strings.ReplaceAll(s, `"`, "#quot;")
	return s
}

func escapeDOT(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}
