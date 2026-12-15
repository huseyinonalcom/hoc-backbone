package assemble

import (
	"testing"

	"github.com/huseyinonalcom/hoc-backbone/internal/adapterclient"
	"github.com/huseyinonalcom/hoc-backbone/internal/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/ir"
	"github.com/huseyinonalcom/hoc-backbone/internal/scan"
)

func rng(sl, sc, el, ec int) ir.Range {
	return ir.Range{
		Start: ir.Pos{sl, sc},
		End:   ir.Pos{el, ec},
	}
}

// §10.5 worked example: H1 and H2 call each other; A -> B merges the
// indirect path (through H1, H2) with the direct call, C -> B is
// indirect only. Records are synthetic (§6.5 shapes); ranges mirror
// the spec example's positions.
func TestHelperCollapse10_5(t *testing.T) {
	const (
		definePath  = "internal/define/define.go"
		bPath       = "internal/b/b.go"
		helpersPath = "internal/helpers/helpers.go"
		aPath       = "internal/a/a.go"
		cPath       = "internal/c/c.go"
	)
	declID := ir.DeclID
	nodeDecl := func(name string, r ir.Range, props map[string]any) adapterclient.AdapterDecl {
		return adapterclient.AdapterDecl{
			Name: name, Primitive: "node", Range: r,
			Tracked: &adapterclient.EntryRef{List: "trackedTypes", Index: 0},
			Props:   props,
		}
	}
	records := []adapterclient.HarvestRecord{
		{
			Record: "file", Path: definePath,
			Declarations: []adapterclient.AdapterDecl{
				{Name: "DefineFn", Primitive: "function", Range: rng(9, 1, 9, 40)},
			},
		},
		{
			Record: "file", Path: bPath,
			Declarations: []adapterclient.AdapterDecl{
				nodeDecl("B", rng(5, 1, 5, 40), map[string]any{"ID": "b"}),
			},
		},
		{
			Record: "file", Path: helpersPath,
			Declarations: []adapterclient.AdapterDecl{
				{Name: "H1", Primitive: "function", Range: rng(5, 1, 5, 16)},
				{Name: "H2", Primitive: "function", Range: rng(6, 1, 6, 30)},
			},
			References: []adapterclient.AdapterReference{
				// func H1() { H2() } — H2 token [5,13]-[5,15]
				{From: "H1", To: declID(helpersPath, "H2"), Range: rng(5, 13, 5, 15), Via: "call", Chain: 0, Index: 0},
				// func H2() { H1(); _ = b.B } — H1 token, B token [6,25]-[6,26]
				{From: "H2", To: declID(helpersPath, "H1"), Range: rng(6, 13, 6, 15), Via: "call", Chain: 1, Index: 0},
				{From: "H2", To: declID(bPath, "B"), Range: rng(6, 25, 6, 26), Via: "reference", Chain: 2, Index: 0},
			},
		},
		{
			Record: "file", Path: aPath,
			Declarations: []adapterclient.AdapterDecl{
				nodeDecl("A", rng(9, 1, 9, 100), map[string]any{
					"ID": "a",
					"Handler": map[string]any{
						"$expr": "function",
						"range": ir.Range{Start: ir.Pos{9, 60}, End: ir.Pos{9, 95}},
						"text":  "func() { helpers.H1(); b.B.Handler() }",
					},
				}),
			},
			References: []adapterclient.AdapterReference{
				// helpers.H1() — H1 token [9,73]-[9,75]
				{From: "A", To: declID(helpersPath, "H1"), Range: rng(9, 73, 9, 75), Via: "call", Chain: 0, Index: 0},
				// b.B.Handler() — B token [9,81]-[9,82]
				{From: "A", To: declID(bPath, "B"), Range: rng(9, 81, 9, 82), Via: "call", Chain: 1, Index: 0},
			},
		},
		{
			Record: "file", Path: cPath,
			Declarations: []adapterclient.AdapterDecl{
				nodeDecl("C", rng(8, 1, 8, 80), map[string]any{"ID": "c"}),
			},
			References: []adapterclient.AdapterReference{
				// helpers.H2() — H2 token [8,73]-[8,75]
				{From: "C", To: declID(helpersPath, "H2"), Range: rng(8, 73, 8, 75), Via: "call", Chain: 0, Index: 0},
			},
		},
	}
	scanRes := &scan.Result{Files: []scan.ScannedFile{
		{Path: definePath, Language: "go"},
		{Path: bPath, Language: "go"},
		{Path: helpersPath, Language: "go"},
		{Path: aPath, Language: "go"},
		{Path: cPath, Language: "go"},
	}}
	res, err := Build(Input{
		Config: &config.Config{NodeTypes: map[string]config.NodeTypeLeaf{
			"Fn": {Type: "Fn"},
		}},
		Scan:         scanRes,
		Records:      records,
		TrackedTypes: []string{"Fn"},
	})
	if err != nil {
		t.Fatal(err)
	}
	aID := declID(aPath, "A")
	bID := declID(bPath, "B")
	cID := declID(cPath, "C")
	h1ID := declID(helpersPath, "H1")
	h2ID := declID(helpersPath, "H2")

	edges := map[string]ir.Edge{}
	for _, e := range res.IR.Edges {
		edges[e.From+"->"+e.To] = e
	}
	if len(res.IR.Edges) != 2 {
		t.Fatalf("edges = %+v, want exactly A->B and C->B", res.IR.Edges)
	}
	ab, ok := edges[aID+"->"+bID]
	if !ok {
		t.Fatalf("A->B edge missing: %+v", res.IR.Edges)
	}
	if ab.Kind != "call" {
		t.Errorf("A->B kind = %q, want call", ab.Kind)
	}
	cifyB, ok := edges[cID+"->"+bID]
	if !ok {
		t.Fatalf("C->B edge missing: %+v", res.IR.Edges)
	}

	// A->B: indirect location (through H1 then H2) merged with the
	// direct call location.
	if len(ab.Locations) != 2 {
		t.Fatalf("A->B locations = %d, want 2: %+v", len(ab.Locations), ab.Locations)
	}
	ind := ab.Locations[0]
	if ind.File != aPath || ind.Range != rng(9, 73, 9, 75) || ind.Via != "call" {
		t.Errorf("A->B indirect location = %+v", ind)
	}
	if len(ind.Through) != 2 ||
		ind.Through[0].Declaration != h1ID || ind.Through[0].Range != rng(5, 13, 5, 15) ||
		ind.Through[1].Declaration != h2ID || ind.Through[1].Range != rng(6, 25, 6, 26) {
		t.Errorf("A->B through = %+v, want H1@[5,13] then H2@[6,25]", ind.Through)
	}
	dir := ab.Locations[1]
	if len(dir.Through) != 0 || dir.Range != rng(9, 81, 9, 82) {
		t.Errorf("A->B direct location = %+v, want no through at [9,81]", dir)
	}

	// C->B: indirect only, through H2 alone (H2->H1 cycle not taken:
	// shortest sequence wins).
	if len(cifyB.Locations) != 1 {
		t.Fatalf("C->B locations = %d, want 1: %+v", len(cifyB.Locations), cifyB.Locations)
	}
	cl := cifyB.Locations[0]
	if len(cl.Through) != 1 || cl.Through[0].Declaration != h2ID ||
		cl.Through[0].Range != rng(6, 25, 6, 26) {
		t.Errorf("C->B through = %+v, want single H2 hop", cl.Through)
	}
}
