package assemble

import (
	"encoding/json"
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

// Props refs to nodes are declarations, not calls: with props decoded
// from adapter JSON, a back-reference to the Feature and the declared
// DbFunction yield only contains edges at the ref's own range, while a
// ref to a named handler function is still followed into its body.
func TestPropsRefsAreDeclaredNotObserved(t *testing.T) {
	const (
		definePath  = "internal/define/define.go"
		featurePath = "internal/feature/feature.go"
		fnPath      = "internal/fn/fn.go"
		otherPath   = "internal/other/other.go"
	)
	declID := ir.DeclID
	var props map[string]any
	if err := json.Unmarshal([]byte(`{
		"Feature": {"$expr": "ref", "ref": "`+declID(featurePath, "Feature")+`", "range": {"start": [6, 11], "end": [6, 26]}, "text": "feature.Feature"},
		"DBFunctions": [{"$expr": "ref", "ref": "`+declID(fnPath, "db")+`", "range": {"start": [7, 30], "end": [7, 32]}, "text": "db"}],
		"Handler": {"$expr": "ref", "ref": "`+declID(fnPath, "handler")+`", "range": {"start": [8, 11], "end": [8, 18]}, "text": "handler"}
	}`), &props); err != nil {
		t.Fatal(err)
	}
	tracked := func(name string, r ir.Range, p map[string]any) adapterclient.AdapterDecl {
		return adapterclient.AdapterDecl{
			Name: name, Primitive: "node", Range: r,
			Tracked: &adapterclient.EntryRef{List: "trackedTypes", Index: 0},
			Props:   p,
		}
	}
	records := []adapterclient.HarvestRecord{
		{Record: "file", Path: definePath, Declarations: []adapterclient.AdapterDecl{
			{Name: "Define", Primitive: "function", Range: rng(3, 1, 3, 40)},
		}},
		{Record: "file", Path: featurePath, Declarations: []adapterclient.AdapterDecl{
			tracked("Feature", rng(3, 1, 3, 40), map[string]any{"Title": "F"}),
		}},
		{Record: "file", Path: otherPath, Declarations: []adapterclient.AdapterDecl{
			tracked("Other", rng(3, 1, 3, 40), map[string]any{"Title": "O"}),
		}},
		{
			Record: "file", Path: fnPath,
			Declarations: []adapterclient.AdapterDecl{
				tracked("db", rng(3, 1, 3, 40), map[string]any{"Title": "D"}),
				tracked("Fn", rng(5, 1, 9, 3), props),
				{Name: "handler", Primitive: "function", Range: rng(11, 1, 14, 2)},
			},
			References: []adapterclient.AdapterReference{
				{From: "Fn", To: declID(featurePath, "Feature"), Range: rng(6, 19, 6, 26), Via: "reference", Chain: 0, Index: 0},
				{From: "Fn", To: declID(fnPath, "db"), Range: rng(7, 30, 7, 32), Via: "reference", Chain: 1, Index: 0},
				{From: "Fn", To: declID(fnPath, "handler"), Range: rng(8, 11, 8, 18), Via: "reference", Chain: 2, Index: 0},
				{From: "handler", To: declID(fnPath, "db"), Range: rng(12, 9, 12, 11), Via: "call", Chain: 3, Index: 0},
				{From: "handler", To: declID(otherPath, "Other"), Range: rng(13, 15, 13, 20), Via: "reference", Chain: 4, Index: 0},
			},
		},
	}
	scanRes := &scan.Result{Files: []scan.ScannedFile{
		{Path: definePath, Language: "go"},
		{Path: featurePath, Language: "go"},
		{Path: fnPath, Language: "go"},
		{Path: otherPath, Language: "go"},
	}}
	res, err := Build(Input{
		Config:       &config.Config{NodeTypes: map[string]config.NodeTypeLeaf{"Node": {Type: "Node"}}},
		Scan:         scanRes,
		Records:      records,
		TrackedTypes: []string{"Node"},
	})
	if err != nil {
		t.Fatal(err)
	}
	fnID := declID(fnPath, "Fn")
	edges := map[string]ir.Edge{}
	for _, e := range res.IR.Edges {
		edges[e.Kind+" "+e.From+"->"+e.To] = e
	}
	want := map[string]ir.Range{
		"contains " + fnID + "->" + declID(featurePath, "Feature"): rng(6, 11, 6, 26),
		"contains " + fnID + "->" + declID(fnPath, "db"):           rng(7, 30, 7, 32),
		"contains " + fnID + "->" + declID(fnPath, "handler"):      rng(8, 11, 8, 18),
	}
	for key, r := range want {
		e, ok := edges[key]
		if !ok {
			t.Errorf("missing edge %s", key)
			continue
		}
		if len(e.Locations) != 1 || e.Locations[0].Range != r || e.Locations[0].Via != "declared" {
			t.Errorf("%s locations = %+v, want one declared location at %v", key, e.Locations, r)
		}
	}
	if _, ok := edges["call "+fnID+"->"+declID(featurePath, "Feature")]; ok {
		t.Error("a props reference to the Feature must not be a call")
	}
	for _, to := range []string{declID(fnPath, "db"), declID(otherPath, "Other")} {
		e, ok := edges["call "+fnID+"->"+to]
		if !ok {
			t.Errorf("missing call %s -> %s through the handler", fnID, to)
			continue
		}
		for _, loc := range e.Locations {
			if len(loc.Through) != 1 || loc.Through[0].Declaration != declID(fnPath, "handler") {
				t.Errorf("call -> %s location %+v, want one hop through handler", to, loc)
			}
		}
	}
	if len(res.IR.Edges) != 5 {
		t.Errorf("edges = %d, want 5: %+v", len(res.IR.Edges), res.IR.Edges)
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
