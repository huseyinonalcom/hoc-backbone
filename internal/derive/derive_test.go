package derive

import (
	"testing"

	"github.com/huseyinonalcom/hoc-backbone/internal/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/ir"
	"github.com/huseyinonalcom/hoc-backbone/internal/scan"
)

func loc(through bool) ir.Location {
	l := ir.Location{File: "src/a.go", Via: "call"}
	if through {
		l.Through = []ir.Hop{{Declaration: "decl:src/h.go#help"}}
	}
	return l
}

// §12: indirect applies to edges with a through location and is
// true exactly when every location has one (the §10.5 example:
// merged direct+indirect is false; indirect-only is true).
func TestIndirectFact(t *testing.T) {
	doc := &ir.IR{
		Nodes: []ir.Node{{BackboneID: "A"}, {BackboneID: "B"}},
		Edges: []ir.Edge{
			{From: "A", To: "B", Kind: "call", Locations: []ir.Location{loc(true), loc(true)}},
			{From: "A", To: "B", Kind: "call", Locations: []ir.Location{loc(false), loc(true)}},
			{From: "A", To: "B", Kind: "call", Locations: []ir.Location{loc(false)}},
			{From: "A", To: "B", Kind: "call"},
		},
	}
	Derive(doc, &config.Config{}, &scan.Result{})

	want := []*bool{nil, nil, nil, nil}
	tru, fls := true, false
	want[0], want[1] = &tru, &fls
	for i, e := range doc.Edges {
		got := e.Derived.Indirect
		if want[i] == nil {
			if got != nil {
				t.Errorf("edge %d: indirect = %v, want omitted", i, *got)
			}
			continue
		}
		if got == nil || *got != *want[i] {
			t.Errorf("edge %d: indirect = %v, want %v", i, got, *want[i])
		}
	}
}
