package rules

import (
	"encoding/json"
	"testing"

	"github.com/huseyinonalcom/hoc-backbone/internal/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/ir"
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

func ctxWithNode(view map[string]any) *predContext {
	ctx := newPredContext()
	ctx.set("node", view)
	return ctx
}

// §13.5: exactly one combinator form; empty allOf is true, empty
// anyOf is false; a predicate naming no form is invalid.
func TestPredicateForms13_5(t *testing.T) {
	roots := map[string]bool{"node": true}
	valid := []*config.Predicate{
		{AllOf: []config.Predicate{}},
		{AnyOf: []config.Predicate{}},
		{Not: &config.Predicate{AllOf: []config.Predicate{}}},
		{Operand: "node.type", Op: "exists"},
	}
	for _, p := range valid {
		if err := validatePredicate(p, roots); err != nil {
			t.Errorf("validatePredicate(%+v): %v", p, err)
		}
	}
	invalid := []*config.Predicate{
		{AllOf: []config.Predicate{}, AnyOf: []config.Predicate{}},
		{AllOf: []config.Predicate{}, Not: &config.Predicate{}},
		{},
	}
	for _, p := range invalid {
		if err := validatePredicate(p, roots); err == nil {
			t.Errorf("validatePredicate(%+v) = nil, want error", p)
		}
	}
	ctx := ctxWithNode(map[string]any{"type": "Function"})
	if !evalPredicate(&config.Predicate{AllOf: []config.Predicate{}}, ctx) {
		t.Error("empty allOf must be true")
	}
	if evalPredicate(&config.Predicate{AnyOf: []config.Predicate{}}, ctx) {
		t.Error("empty anyOf must be false")
	}
}

// §13.5: contains checks presence of the rhs value; an absent $ref
// never equals a null element.
func TestContainsAbsentRef13_5(t *testing.T) {
	ctx := ctxWithNode(map[string]any{
		"props": map[string]any{"list": []any{nil, float64(1)}},
	})
	absent := &config.Predicate{
		Operand: "node.props.list", Op: "contains",
		Value: config.JSON(`{"$ref":"node.props.missing"}`),
	}
	if evalPredicate(absent, ctx) {
		t.Error("absent $ref must not match the null element")
	}
	nullRhs := &config.Predicate{
		Operand: "node.props.list", Op: "contains",
		Value: config.JSON(`null`),
	}
	if !evalPredicate(nullRhs, ctx) {
		t.Error("literal null rhs must match the null element")
	}
}

// §13.5: no array projection — a path may not cross an array.
func TestNoArrayProjection13_5(t *testing.T) {
	ctx := ctxWithNode(map[string]any{
		"props": map[string]any{
			"items": []any{map[string]any{"ref": "a"}},
		},
	})
	if _, ok, err := ctx.resolvePath("node.props.items.ref"); err != nil || ok {
		t.Errorf("node.props.items.ref = ok=%v err=%v, want absent", ok, err)
	}
	if _, ok, err := ctx.resolvePath("node.props.items"); err != nil || !ok {
		t.Errorf("node.props.items = ok=%v err=%v, want present", ok, err)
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
	// where caller.* is the §13.5.1 aggregate list root.
	return config.Config{Rules: []config.Rule{{
		ID:      id,
		Subject: &config.Subject{One: "Function"},
		Condition: config.Condition{
			Where: where,
		},
		Result: config.RuleResult{Message: msg},
	}}}
}

// §13.5: caller.count is 0 (present) for uncalled nodes; caller.ids
// lists callers; rule.id is the rule's id.
func TestCallerViews13_5(t *testing.T) {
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

// §13.5: an unknown condition.source is rule-invalid; a vacuous
// canNotCall with a bad placeholder is rule-invalid, not the
// vacuous warning.
func TestSourceAndVacuousPlaceholder13_5(t *testing.T) {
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

// §16.1 S6: an off rule is not evaluated at all — invalid selector,
// invalid on form, and invalid placeholders are all skipped.
func TestOffRuleSkipped16_1(t *testing.T) {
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

// §13.6: on:"edge" — {name} is the edge key and {type} renders
// empty; an invalid root (node) in an on-edge where is rejected.
func TestEdgePlaceholders13_6(t *testing.T) {
	doc := batchDoc()
	cfg := &config.Config{Rules: []config.Rule{{
		ID:   "e1",
		On:   "edge",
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
	wantKey := ir.EdgeKey("b", "a", "call", false)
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

// §13.6: placeholder availability is per rule kind.
func TestPlaceholderAvailability13_6(t *testing.T) {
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
