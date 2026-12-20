package graph

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
)

func rng(line, col int) *ir.Range {
	return &ir.Range{Start: ir.Pos{line, col}, End: ir.Pos{line, col + 1}}
}

// Graph errors sort as document errors —
// (file, range.start, class, id), absent values first.
func TestGraphErrorOrder(t *testing.T) {
	doc := ir.IR{Errors: []ir.DocError{
		{Class: "kernel", ID: "backbone/kernel/invariant", File: "b.go"},
		{Class: "code", ID: "backbone/ts/ts1005", File: "a.go", Range: rng(5, 1)},
		{Class: "code", ID: "backbone/ts/ts2000", File: "a.go"},
		{Class: "kernel", ID: "backbone/adapter/crash", File: "a.go", Range: rng(2, 1)},
		{Class: "code", ID: "backbone/ts/ts1005", File: "a.go", Range: rng(2, 1)},
	}}
	got := docErrors(doc)
	want := []struct {
		class, id, file string
	}{
		{"code", "backbone/ts/ts2000", "a.go"},          // no range first
		{"code", "backbone/ts/ts1005", "a.go"},          // range 2:1, class code < kernel
		{"kernel", "backbone/adapter/crash", "a.go"},    // range 2:1
		{"code", "backbone/ts/ts1005", "a.go"},          // range 5:1
		{"kernel", "backbone/kernel/invariant", "b.go"}, // file b.go last
	}
	if len(got) != len(want) {
		t.Fatalf("got %d errors, want %d", len(got), len(want))
	}
	for i, w := range want {
		if got[i].Class != w.class || got[i].ID != w.id || got[i].File != w.file {
			t.Errorf("errors[%d] = %+v, want %+v", i, got[i], w)
		}
	}
}

// The empty graph is exactly ir.EmptyGraphMMD/ir.EmptyGraphDOT.
func TestEmptyGraph(t *testing.T) {
	g, jsonBytes, mmd, dot, faults := Render(ir.IR{})
	if len(faults) != 0 {
		t.Fatalf("faults = %v, want none", faults)
	}
	if !bytes.Equal(mmd, []byte(ir.EmptyGraphMMD)) {
		t.Errorf("mmd = %q, want ir.EmptyGraphMMD", mmd)
	}
	if !bytes.Equal(dot, []byte(ir.EmptyGraphDOT)) {
		t.Errorf("dot = %q, want ir.EmptyGraphDOT", dot)
	}
	var decoded ir.Graph
	if err := json.Unmarshal(jsonBytes, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Vertices) != 0 || len(decoded.Edges) != 0 {
		t.Errorf("empty graph = %+v", decoded)
	}
	_ = g
}

// A vertex that cannot be rendered is omitted from all three
// files and reported as backbone/graph/render-failed.
func TestRenderOmission(t *testing.T) {
	doc := ir.IR{
		Nodes: []ir.Node{
			{BackboneID: "", Type: "Function", File: "a.go"},
			{BackboneID: "decl:a.go#Ok", Type: "Function", File: "a.go"},
		},
		Errors: []ir.DocError{{Class: "kernel", ID: "backbone/kernel/invariant"}},
	}
	g, jsonBytes, mmd, dot, faults := Render(doc)
	if len(faults) != 1 || faults[0].ID != RenderFaultID || faults[0].Class != "kernel" {
		t.Fatalf("faults = %+v, want one render-failed kernel fault", faults)
	}
	if len(g.Vertices) != 1 || g.Vertices[0].ID != "decl:a.go#Ok" {
		t.Fatalf("vertices = %+v, want only the renderable node", g.Vertices)
	}
	if !bytes.Contains(jsonBytes, []byte(RenderFaultID)) {
		t.Errorf("graph.json must carry the render-failed error: %s", jsonBytes)
	}
	if !bytes.Contains(mmd, []byte("%% error [kernel] "+RenderFaultID)) {
		t.Errorf("mmd must carry the error line: %s", mmd)
	}
	if !bytes.Contains(dot, []byte("// error [kernel] "+RenderFaultID)) {
		t.Errorf("dot must carry the error line: %s", dot)
	}
	if strings.Contains(string(mmd), "v0[\"\"") {
		t.Errorf("mmd must omit the unrenderable vertex: %s", mmd)
	}
}
