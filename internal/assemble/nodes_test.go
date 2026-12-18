package assemble

import (
	"testing"

	"github.com/huseyinonalcom/hoc-backbone/internal/ir"
)

// §8.2/§8.4: $dynamic is stored in props; constructor calls inside
// it are not nodes (demoted to plain calls, adapter payload gone).
func TestTransformKeepsDynamic(t *testing.T) {
	a := &assembler{in: Input{TrackedTypes: []string{"Thing"}}}
	owner := &nodeWork{node: &ir.Node{BackboneID: "decl:a.go#X"}}
	tc := &transformCtx{a: a, owner: owner, file: "a.go"}
	props := map[string]any{
		"name": "x",
		"$dynamic": []any{
			map[string]any{
				"$expr":       "node",
				"range":       map[string]any{"start": []any{1, 1}, "end": []any{1, 2}},
				"text":        "Make()",
				"constructor": map[string]any{"list": "trackedTypes", "index": 0},
				"props":       map[string]any{"ID": "nested"},
			},
			map[string]any{
				"$expr": "ref",
				"range": map[string]any{"start": []any{2, 1}, "end": []any{2, 2}},
				"text":  "SomeRef",
				"ref":   "ext:example.com/pkg#SomeRef",
			},
		},
	}
	out, ok := tc.transform(props).(map[string]any)
	if !ok {
		t.Fatalf("transform did not return a map: %T", tc.transform(props))
	}
	dyn, ok := out["$dynamic"].([]any)
	if !ok || len(dyn) != 2 {
		t.Fatalf("$dynamic missing from output: %v", out)
	}
	first := dyn[0].(map[string]any)
	if first["$expr"] != "call" {
		t.Errorf("node-kind $dynamic entry = %v, want demoted to call", first["$expr"])
	}
	if _, leaked := first["constructor"]; leaked {
		t.Error("constructor payload leaked into $dynamic entry")
	}
	if _, leaked := first["props"]; leaked {
		t.Error("props payload leaked into $dynamic entry")
	}
	if len(a.nodes) != 0 {
		t.Errorf("$dynamic constructor call created %d nodes, want 0", len(a.nodes))
	}
}

// §8.4: an invalid constructor index creates no node and leaks no
// adapter fields.
func TestTransformInvalidCtorIndexStripped(t *testing.T) {
	a := &assembler{in: Input{TrackedTypes: []string{"Thing"}}}
	owner := &nodeWork{node: &ir.Node{BackboneID: "decl:a.go#X"}}
	tc := &transformCtx{a: a, owner: owner, file: "a.go"}
	expr := map[string]any{
		"$expr":       "node",
		"text":        "Make()",
		"constructor": map[string]any{"list": "trackedTypes", "index": 99},
		"props":       map[string]any{"ID": "x"},
	}
	out, ok := tc.transform(expr).(map[string]any)
	if !ok {
		t.Fatalf("transform did not return a map for %v", expr)
	}
	if _, leaked := out["constructor"]; leaked {
		t.Error("constructor payload leaked for invalid index")
	}
	if _, leaked := out["props"]; leaked {
		t.Error("props payload leaked for invalid index")
	}
	if len(a.nodes) != 0 {
		t.Errorf("invalid index created %d nodes, want 0", len(a.nodes))
	}
}

// §10.3: nested-path descent crosses arrays (float64 wire indices),
// plain objects, and nested-node boundaries to the innermost node.
func TestNodeAtPathDescent(t *testing.T) {
	top := &nodeWork{node: &ir.Node{
		BackboneID: "decl:a.go#Fn",
		Props: map[string]any{
			"Validators": []any{
				map[string]any{"$expr": "node", "ref": "decl:a.go#Fn~Validators.0"},
			},
			"Input": map[string]any{
				"Sub": map[string]any{"$expr": "node", "ref": "decl:a.go#Fn~Input.Sub"},
			},
		},
	}}
	v0 := &nodeWork{node: &ir.Node{
		BackboneID: "decl:a.go#Fn~Validators.0",
		Props:      map[string]any{"Inner": map[string]any{"$expr": "node", "ref": "decl:a.go#Fn~Validators.0~Inner"}},
	}}
	sub := &nodeWork{node: &ir.Node{BackboneID: "decl:a.go#Fn~Input.Sub", Props: map[string]any{}}}
	inner := &nodeWork{node: &ir.Node{BackboneID: "decl:a.go#Fn~Validators.0~Inner", Props: map[string]any{}}}
	a := &assembler{nodeByID: map[string]*nodeWork{
		top.node.BackboneID:   top,
		v0.node.BackboneID:    v0,
		sub.node.BackboneID:   sub,
		inner.node.BackboneID: inner,
	}, declNodeID: map[string]string{}}
	cases := []struct {
		name string
		segs []any
		want string
		ok   bool
	}{
		{"array index wire float64", []any{"Validators", float64(0)}, v0.node.BackboneID, true},
		{"array index int", []any{"Validators", 0}, v0.node.BackboneID, true},
		{"plain object descent", []any{"Input", "Sub"}, sub.node.BackboneID, true},
		{"nested in nested", []any{"Validators", float64(0), "Inner"}, inner.node.BackboneID, true},
		{"missing segment", []any{"Nope"}, top.node.BackboneID, false},
		{"empty path", nil, top.node.BackboneID, true},
	}
	for _, tc := range cases {
		got, ok := a.nodeAtPath(top, tc.segs)
		if got.node.BackboneID != tc.want || ok != tc.ok {
			t.Errorf("%s: nodeAtPath(%v) = %s,%v want %s,%v", tc.name, tc.segs, got.node.BackboneID, ok, tc.want, tc.ok)
		}
	}
}

// §8.2/§10.1: stored $expr refs to declarations that are part of a
// node read as the node's backbone-id; other refs stay untouched.
func TestRemapExprRefs(t *testing.T) {
	declNodeID := map[string]string{
		"decl:a.go#Bound": "decl:a.go#Owner",
		"decl:a.go#Own":   "decl:a.go#Own",
	}
	props := map[string]any{
		"bound": map[string]any{"$expr": "ref", "ref": "decl:a.go#Bound", "text": "Bound"},
		"call":  map[string]any{"$expr": "call", "ref": "decl:a.go#Bound", "text": "Bound()"},
		"free":  map[string]any{"$expr": "ref", "ref": "decl:a.go#Free", "text": "Free"},
		"ext":   map[string]any{"$expr": "ref", "ref": "ext:example.com/pkg#Thing", "text": "Thing"},
		"list":  []any{map[string]any{"$expr": "ref", "ref": "decl:a.go#Bound"}},
	}
	remapExprRefs(props, declNodeID)
	cases := map[string]string{
		"bound": "decl:a.go#Owner",
		"call":  "decl:a.go#Owner",
		"free":  "decl:a.go#Free",
		"ext":   "ext:example.com/pkg#Thing",
	}
	for key, want := range cases {
		got := props[key].(map[string]any)["ref"]
		if got != want {
			t.Errorf("%s ref = %v, want %v", key, got, want)
		}
	}
	if got := props["list"].([]any)[0].(map[string]any)["ref"]; got != "decl:a.go#Owner" {
		t.Errorf("nested list ref = %v, want decl:a.go#Owner", got)
	}
}
