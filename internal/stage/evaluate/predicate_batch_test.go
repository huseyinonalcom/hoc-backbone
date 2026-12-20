package evaluate

import (
	"encoding/json"
	"testing"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/edgekey"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/irview"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/nodectx"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/predctx"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/predeval"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/predvalidate"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
)

func propsOf(t *testing.T, m map[string]any) map[string]json.RawMessage {
	t.Helper()
	out := map[string]json.RawMessage{}
	for k, v := range m {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		out[k] = b
	}
	return out
}

func ctxWithNode(view map[string]any) *predctx.Context {
	ctx := &predctx.Context{Roots: map[string]any{}}
	setRoot(ctx, "node", view)
	return ctx
}

// Exactly one combinator form; empty allOf is true, empty
// anyOf is false; a predicate naming no form is invalid.
func TestPredicateForms(t *testing.T) {
	roots := map[string]bool{"node": true}
	valid := []*config.Predicate{
		{AllOf: []config.Predicate{}},
		{AnyOf: []config.Predicate{}},
		{Not: &config.Predicate{AllOf: []config.Predicate{}}},
		{Operand: "node.type", Op: "exists"},
	}
	for _, p := range valid {
		if err := predvalidate.Validate(p, roots, nil); err != nil {
			t.Errorf("predvalidate.Validate(%+v): %v", p, err)
		}
	}
	invalid := []*config.Predicate{
		{AllOf: []config.Predicate{}, AnyOf: []config.Predicate{}},
		{AllOf: []config.Predicate{}, Not: &config.Predicate{}},
		{},
	}
	for _, p := range invalid {
		if err := predvalidate.Validate(p, roots, nil); err == nil {
			t.Errorf("predvalidate.Validate(%+v) = nil, want error", p)
		}
	}
	ctx := ctxWithNode(map[string]any{"type": "Function"})
	if !predeval.Eval(&config.Predicate{AllOf: []config.Predicate{}}, ctx) {
		t.Error("empty allOf must be true")
	}
	if predeval.Eval(&config.Predicate{AnyOf: []config.Predicate{}}, ctx) {
		t.Error("empty anyOf must be false")
	}
}

// Contains checks presence of the rhs value; an absent $ref
// never equals a null element.
func TestContainsAbsentRef(t *testing.T) {
	ctx := ctxWithNode(map[string]any{
		"props": map[string]any{"list": []any{nil, float64(1)}},
	})
	absent := &config.Predicate{
		Operand: "node.props.list", Op: "contains",
		Value: config.JSON(`{"$ref":"node.props.missing"}`),
	}
	if predeval.Eval(absent, ctx) {
		t.Error("absent $ref must not match the null element")
	}
	nullRhs := &config.Predicate{
		Operand: "node.props.list", Op: "contains",
		Value: config.JSON(`null`),
	}
	if !predeval.Eval(nullRhs, ctx) {
		t.Error("literal null rhs must match the null element")
	}
}

// A plain segment on an array reads it from every element: elements
// lacking it are omitted, array results flatten one level, and a path
// that resolves on no element is absent. Indices still index.
func TestArrayFanOut(t *testing.T) {
	ctx := ctxWithNode(map[string]any{
		"props": map[string]any{
			"items": []any{
				map[string]any{"ref": "a", "tags": []any{"x", "y"}},
				map[string]any{"other": true},
				map[string]any{"ref": "b", "tags": []any{"z"}},
			},
			"empty": []any{},
		},
	})
	cases := []struct {
		path string
		want any
	}{
		{"node.props.items.ref", []any{"a", "b"}},
		{"node.props.items.tags", []any{"x", "y", "z"}},
		{"node.props.items[2].ref", "b"},
		{"node.props.items", nil},
	}
	for _, c := range cases {
		got, ok, err := predctx.Resolve(ctx, c.path)
		if err != nil || !ok {
			t.Errorf("%s: ok=%v err=%v, want present", c.path, ok, err)
			continue
		}
		if c.want != nil && canonicalJSON(got) != canonicalJSON(c.want) {
			t.Errorf("%s = %s, want %s", c.path, canonicalJSON(got), canonicalJSON(c.want))
		}
	}
	for _, path := range []string{"node.props.items.missing", "node.props.empty.ref"} {
		if _, ok, err := predctx.Resolve(ctx, path); err != nil || ok {
			t.Errorf("%s: ok=%v err=%v, want absent", path, ok, err)
		}
	}
	declared := &config.Predicate{Operand: "node.props.items.ref", Op: "contains", Value: config.JSON(`"b"`)}
	if !predeval.Eval(declared, ctx) {
		t.Error("node.props.items.ref contains b must be true")
	}
}

// Comparisons on node type paths must name known node types.
func TestNodeTypeValues(t *testing.T) {
	roots := map[string]bool{"node": true, "caller": true, "callee": true, "rule": true}
	known := map[string]bool{"Functionality": true, "DbFunction": true}
	valid := []*config.Predicate{
		{Operand: "callee.type", Op: "equals", Value: config.JSON(`"Functionality"`)},
		{Operand: "caller.nodeType", Op: "notEquals", Value: config.JSON(`"DbFunction"`)},
		{Operand: "node.type", Op: "in", Value: config.JSON(`["Functionality","DbFunction"]`)},
		{Operand: "rule.subjects.type", Op: "contains", Value: config.JSON(`"DbFunction"`)},
		{Operand: "callee.type", Op: "equals", Value: config.JSON(`{"$ref":"caller.type"}`)},
		{Operand: "node.type", Op: "matches", Value: config.JSON(`{"regex":"^Db"}`)},
		{Operand: "node.props.type", Op: "equals", Value: config.JSON(`"anything"`)},
	}
	for _, p := range valid {
		if err := predvalidate.Validate(p, roots, known); err != nil {
			t.Errorf("%s %s %s: %v", p.Operand, p.Op, p.Value, err)
		}
	}
	invalid := []*config.Predicate{
		{Operand: "callee.type", Op: "equals", Value: config.JSON(`"EntryPoint"`)},
		{Operand: "caller.type", Op: "equals", Value: config.JSON(`{"type":"Functionality"}`)},
		{Operand: "node.type", Op: "in", Value: config.JSON(`["Functionality","DBFunction"]`)},
		{Operand: "node.type", Op: "in", Value: config.JSON(`"Functionality"`)},
	}
	for _, p := range invalid {
		if err := predvalidate.Validate(p, roots, known); err == nil {
			t.Errorf("%s %s %s: want error", p.Operand, p.Op, p.Value)
		}
	}
}

func batchDoc() *ir.IR {
	rng := ir.Range{Start: ir.Pos{1, 1}, End: ir.Pos{1, 2}}
	mk := func(id, name string) ir.Node {
		return ir.Node{
			BackboneID: id, Type: "Function", File: "src/a.go",
			Props: map[string]any{"name": name},
			Range: rng,
		}
	}
	a, b, c := mk("a", "A"), mk("b", "B"), mk("c", "C")
	a.Derived.Callers = ir.Callers{Count: 2, IDs: []string{"b", "c"}}
	loc := []ir.Location{{File: "src/a.go", Range: rng}}
	return &ir.IR{
		Files: []ir.FileEntry{{Path: "src/a.go"}},
		Nodes: []ir.Node{a, b, c},
		Edges: []ir.Edge{
			{Kind: "call", From: "b", To: "a", Locations: loc},
			{Kind: "call", From: "c", To: "a", Locations: loc},
		},
	}
}

func nodeRule(id string, where *config.Predicate, msg string) config.Config {
	// Where-only node rule: the predicate runs in node context,
	// where caller.* is the aggregate list root.
	return config.Config{Rules: []config.Rule{{
		ID:      id,
		Subject: &config.Subject{One: "Function"},
		Condition: config.Condition{
			Where: where,
		},
		Result: config.RuleResult{Message: msg},
	}}}
}

// Caller.count is 0 (present) for uncalled nodes; caller.ids
// lists callers; rule.id is the rule's id.
func TestCallerViews(t *testing.T) {
	doc := batchDoc()
	// caller.count == 0 matches only the uncalled nodes B and C.
	zero := &config.Predicate{Operand: "caller.count", Op: "equals", Value: config.JSON(`0`)}
	out, err := Evaluate(doc, ptr(nodeRule("z1", zero, "{name}")), Options{})
	if err != nil {
		t.Fatal(err)
	}
	rs := byRuleID(out, "z1")
	if len(rs) != 2 {
		t.Fatalf("caller.count==0 results = %d, want 2 (B and C)", len(rs))
	}
	// caller.ids contains "b" matches only A.
	contains := &config.Predicate{Operand: "caller.ids", Op: "contains", Value: config.JSON(`"b"`)}
	out, err = Evaluate(doc, ptr(nodeRule("c1", contains, "{name}")), Options{})
	if err != nil {
		t.Fatal(err)
	}
	rs = byRuleID(out, "c1")
	if len(rs) != 1 || rs[0].BackboneID != "a" {
		t.Fatalf("caller.ids contains b = %+v, want only a", rs)
	}
	// rule.id equals the rule id matches every subject.
	rid := &config.Predicate{Operand: "rule.id", Op: "equals", Value: config.JSON(`"r1"`)}
	out, err = Evaluate(doc, ptr(nodeRule("r1", rid, "{name}")), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if rs := byRuleID(out, "r1"); len(rs) != 3 {
		t.Fatalf("rule.id==r1 results = %d, want 3", len(rs))
	}
}

func ptr(c config.Config) *config.Config { return &c }

// Reference following: a segment that is not a key of a ref
// $expr continues on the target node, or on the target declaration
// when the node lacks it; the $expr's own keys still read directly.
func TestPathFollowsReferences(t *testing.T) {
	doc := batchDoc()
	doc.Nodes[0].Props = map[string]any{
		"Feature": map[string]any{"$expr": "ref", "ref": "b", "text": "fb"},
		"Input":   map[string]any{"$expr": "ref", "ref": "decl:src/a.go#In", "text": "In"},
	}
	doc.Files[0].Declarations = []ir.Declaration{{
		ID: "decl:src/a.go#In", Name: "In", Primitive: "type",
		Fields: []ir.Field{{Name: "ID", Type: "string"}},
	}}
	s := nodectx.Build(irview.Build(doc), &doc.Nodes[0])
	cases := []struct {
		path string
		want any
	}{
		{"node.props.Feature.props.name", "B"},
		{"node.props.Feature.text", "fb"},
		{"node.props.Feature.ref", "b"},
		{"node.props.Input.name", "In"},
		{"node.props.Input.fields.name", []any{"ID"}},
	}
	for _, c := range cases {
		got, ok, err := predctx.Resolve(s, c.path)
		if err != nil || !ok || canonicalJSON(got) != canonicalJSON(c.want) {
			t.Errorf("%s = %v (present %v, err %v), want %v", c.path, got, ok, err, c.want)
		}
	}
	if _, ok, _ := predctx.Resolve(s, "node.props.Feature.props.missing"); ok {
		t.Error("node.props.Feature.props.missing resolved, want absent")
	}
}

// An unknown condition.source is rule-invalid; a vacuous
// canNotCall with a bad placeholder is rule-invalid, not the
// vacuous warning.
func TestSourceAndVacuousPlaceholder(t *testing.T) {
	doc := batchDoc()
	badSource := &config.Config{Rules: []config.Rule{{
		ID:      "s1",
		Subject: &config.Subject{One: "Function"},
		Condition: config.Condition{
			CanCall: []string{"Function"},
			Source:  "nonsense",
		},
		Result: config.RuleResult{Message: "x"},
	}}}
	if _, err := Evaluate(doc, badSource, Options{}); err == nil {
		t.Fatal("unknown condition.source must be an error")
	}
	vacuousBad := &config.Config{Rules: []config.Rule{{
		ID:      "v1",
		Subject: &config.Subject{One: "Function"},
		Condition: config.Condition{
			CanNotCall: []string{},
		},
		Result: config.RuleResult{Message: "{bogus}"},
	}}}
	if _, err := Evaluate(doc, vacuousBad, Options{}); err == nil {
		t.Fatal("vacuous rule with a bad placeholder must be rule-invalid")
	}
}

// S6: an off rule is not evaluated at all — invalid selector,
// invalid on form, and invalid placeholders are all skipped.
func TestOffRuleSkipped(t *testing.T) {
	doc := batchDoc()
	cfg := &config.Config{Rules: []config.Rule{{
		ID:      "off1",
		On:      "declaration",
		Subject: &config.Subject{One: "call["},
		Condition: config.Condition{
			Where: &config.Predicate{Operand: "declaration.name", Op: "exists"},
		},
		Result: config.RuleResult{Message: "{bogus}"},
	}}}
	out, err := Evaluate(doc, cfg, Options{CliSeverity: map[string]string{"off1": "off"}})
	if err != nil {
		t.Fatalf("off rule must not error: %v", err)
	}
	if len(byRuleID(out, "off1")) != 0 {
		t.Fatalf("off rule produced results: %+v", byRuleID(out, "off1"))
	}
}

// On:"edge" — {name} is the edge key and {type} renders
// empty; an invalid root (node) in an on-edge where is rejected.
func TestEdgePlaceholders(t *testing.T) {
	doc := batchDoc()
	cfg := &config.Config{Rules: []config.Rule{{
		ID: "e1",
		On: "edge",
		Condition: config.Condition{
			Where: &config.Predicate{Operand: "callee.type", Op: "exists"},
		},
		Result: config.RuleResult{Message: "'{id}'|'{name}'|'{type}'"},
	}}}
	out, err := Evaluate(doc, cfg, Options{})
	if err != nil {
		t.Fatal(err)
	}
	rs := byRuleID(out, "e1")
	if len(rs) != 2 {
		t.Fatalf("got %d results, want 2", len(rs))
	}
	wantKey := edgekey.Build("b", "a", "call", false)
	wantMsg := "'" + wantKey + "'|'" + wantKey + "'|''"
	found := false
	for _, r := range rs {
		if r.Message == wantMsg {
			found = true
		}
	}
	if !found {
		t.Errorf("no result with message %q; got %q", wantMsg, rs[0].Message)
	}

	badWhere := &config.Config{Rules: []config.Rule{{
		ID: "e2",
		On: "edge",
		Condition: config.Condition{
			Where: &config.Predicate{Operand: "node.type", Op: "exists"},
		},
		Result: config.RuleResult{Message: "x"},
	}}}
	if _, err := Evaluate(doc, badWhere, Options{}); err == nil {
		t.Error("on-edge where with node root must be rejected")
	}
}

// Placeholder availability is per rule kind.
func TestPlaceholderAvailability(t *testing.T) {
	doc := batchDoc()
	fileRule := func(msg string) *config.Config {
		return &config.Config{Rules: []config.Rule{{
			ID: "f1",
			On: "file",
			Condition: config.Condition{
				Where: &config.Predicate{Operand: "file.path", Op: "exists"},
			},
			Result: config.RuleResult{Message: msg},
		}}}
	}
	if _, err := Evaluate(doc, fileRule("{type} x"), Options{}); err == nil {
		t.Error("{type} on a file rule must be rule-invalid")
	}
	if _, err := Evaluate(doc, fileRule("{file} x"), Options{}); err != nil {
		t.Errorf("{file} on a file rule must be valid: %v", err)
	}
	if _, err := Evaluate(doc, fileRule("{from} x"), Options{}); err == nil {
		t.Error("{from} on a file rule must be rule-invalid")
	}
}

func byRuleID(results []ir.Result, id string) []ir.Result {
	var out []ir.Result
	for _, r := range results {
		if r.RuleID == id {
			out = append(out, r)
		}
	}
	return out
}
