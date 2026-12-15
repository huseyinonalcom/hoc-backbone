// Package graph renders the §18 artefacts (graph.json/mmd/dot)
// from an assembled IR. Edge building (§10, including helper
// collapse) lives in internal/assemble.
package graph

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/canon"
	"github.com/huseyinonalcom/hoc-backbone/internal/ir"
)

// EmptyMMD is graph.mmd with no vertices (§18.4): two header lines and one final LF.
func EmptyMMD() []byte {
	return []byte("flowchart LR\n%% backbone graph irVersion=" + ir.IRVersion + "\n")
}

// EmptyDOT is graph.dot with no vertices (§18.4).
func EmptyDOT() []byte {
	return []byte("digraph backbone {\n  // backbone graph irVersion=" + ir.IRVersion + "\n  rankdir=LR;\n}\n")
}


// RenderFaultID is the §18.4 rendering-failure error id.
const RenderFaultID = "backbone/graph/render-failed"

// Render builds graph.json, graph.mmd, and graph.dot for a non-empty
// IR (§18). A vertex that cannot be rendered (empty id) is omitted
// from all three files and reported as a render-failed fault
// (§18.4); the returned faults are document-level kernel entries for
// the crash report and kernel-fault aggregation. They never enter
// ir.json (the caller keeps them out of the IR body).
func Render(doc ir.IR) (ir.Graph, []byte, []byte, []byte, []ir.DocError) {
	verts := buildVertices(doc)
	var faults []ir.DocError
	kept := verts[:0]
	for _, v := range verts {
		if v.id == "" {
			faults = append(faults, ir.DocError{
				Class: "kernel", ID: RenderFaultID,
				Detail: fmt.Sprintf("graph vertex omitted: %s %q cannot be rendered", v.kind, v.label),
			})
			continue
		}
		kept = append(kept, v)
	}
	verts = kept
	edges := resolvedEdges(doc)
	nameOf := map[string]string{}
	g := ir.Graph{
		IRVersion: ir.IRVersion,
		Vertices:  []ir.Vertex{},
		Edges:     []ir.GraphEdge{},
		Meta: ir.GraphMeta{
			Kernel: doc.Meta.Kernel,
			RunID:  doc.Meta.RunID,
		},
	}
	for i, v := range verts {
		nameOf[v.id] = "v" + itoa(i)
		gv := ir.Vertex{ID: v.id, Kind: v.kind, Label: v.label, File: v.file, Class: v.class}
		if v.node != nil {
			gv.Class = ""
			gv.Derived = &ir.VertexDerived{
				Callers: ir.CallersCount{Count: v.node.Derived.Callers.Count},
				InCycle: v.node.Derived.InCycle,
			}
		}
		g.Vertices = append(g.Vertices, gv)
	}
	keptEdges := edges[:0]
	for _, e := range edges {
		if _, ok := nameOf[e.From]; !ok {
			continue
		}
		if _, ok := nameOf[e.To]; !ok {
			continue
		}
		keptEdges = append(keptEdges, e)
		g.Edges = append(g.Edges, ir.GraphEdge{From: e.From, To: e.To, Kind: e.Kind, Sources: e.Sources})
	}
	edges = keptEdges
	errs := docErrorsWithFaults(doc, faults)
	if len(errs) > 0 {
		g.Errors = errs
	}
	jsonBytes, err := canon.MarshalFile(g)
	if err != nil {
		// Total rendering failure (§18.4): header-only files carrying
		// the error lines. Unreachable with the current value graph;
		// kept so a future unrenderable value degrades per spec.
		faults = append(faults, ir.DocError{
			Class: "kernel", ID: RenderFaultID,
			Detail: fmt.Sprintf("graph rendering failed: %v", err),
		})
		errs = docErrorsWithFaults(doc, faults)
		g = ir.Graph{
			IRVersion: ir.IRVersion,
			Vertices:  []ir.Vertex{},
			Edges:     []ir.GraphEdge{},
			Errors:    errs,
			Meta: ir.GraphMeta{
				Kernel: doc.Meta.Kernel,
				RunID:  doc.Meta.RunID,
			},
		}
		jsonBytes, _ = canon.MarshalFile(g)
		return g, jsonBytes, renderMMD(nil, nil, errs, nil), renderDOT(nil, nil, errs, nil), faults
	}
	return g, jsonBytes, renderMMD(verts, edges, errs, nameOf), renderDOT(verts, edges, errs, nameOf), faults
}

// docErrorsWithFaults merges document errors with render faults and
// projects them sorted per §11.13 (§18.1).
func docErrorsWithFaults(doc ir.IR, faults []ir.DocError) []ir.GraphError {
	if len(faults) == 0 {
		return docErrors(doc)
	}
	merged := append(append([]ir.DocError(nil), doc.Errors...), faults...)
	return docErrors(ir.IR{Errors: merged})
}

func renderMMD(verts []vertexWork, edges []ir.Edge, errs []ir.GraphError, nameOf map[string]string) []byte {
	var b strings.Builder
	b.WriteString("flowchart LR\n")
	b.WriteString("%% backbone graph irVersion=" + ir.IRVersion + "\n")
	for _, e := range errs {
		b.WriteString("%% error [" + e.Class + "] " + e.ID + "\n")
	}
	for _, v := range verts {
		if v.kind == "error" {
			b.WriteString("  " + nameOf[v.id] + `{{"error: ` + escapeMMD(v.label) + "\"}}\n")
		} else {
			b.WriteString("  " + nameOf[v.id] + `["` + escapeMMD(v.label) + "\"]\n")
		}
	}
	for _, e := range edges {
		arrow := " -.->|"
		if hasObserved(e) {
			arrow = " -->|"
		}
		b.WriteString("  " + nameOf[e.From] + arrow + e.Kind + "| " + nameOf[e.To] + "\n")
	}
	return []byte(b.String())
}

func renderDOT(verts []vertexWork, edges []ir.Edge, errs []ir.GraphError, nameOf map[string]string) []byte {
	var b strings.Builder
	b.WriteString("digraph backbone {\n")
	b.WriteString("  // backbone graph irVersion=" + ir.IRVersion + "\n")
	for _, e := range errs {
		b.WriteString("  // error [" + e.Class + "] " + e.ID + "\n")
	}
	b.WriteString("  rankdir=LR;\n")
	for _, v := range verts {
		if v.kind == "error" {
			b.WriteString("  " + nameOf[v.id] + ` [label="error: ` + escapeDOT(v.label) + `", color=red];` + "\n")
		} else {
			b.WriteString("  " + nameOf[v.id] + ` [label="` + escapeDOT(v.label) + `"];` + "\n")
		}
	}
	for _, e := range edges {
		style := ""
		if !hasObserved(e) {
			style = ", style=dashed"
		}
		b.WriteString("  " + nameOf[e.From] + " -> " + nameOf[e.To] + ` [label="` + e.Kind + `"` + style + "];\n")
	}
	b.WriteString("}\n")
	return []byte(b.String())
}

func itoa(n int) string {
	return strconv.Itoa(n)
}
