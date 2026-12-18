package selector

import (
	"testing"

	"github.com/huseyinonalcom/hoc-backbone/internal/ir"
)

// Relations are relative to the subject (§13.4) over contains edges.
func TestRelationDirections(t *testing.T) {
	doc := &ir.IR{
		Files: []ir.FileEntry{{Path: "a.go", Language: "go"}},
		Nodes: []ir.Node{
			{BackboneID: "parent", Type: "Functionality", File: "a.go"},
			{BackboneID: "child1", Type: "Functionality", File: "a.go"},
			{BackboneID: "child2", Type: "Functionality", File: "a.go"},
			{BackboneID: "other", Type: "Functionality", File: "a.go"},
		},
		Edges: []ir.Edge{
			{From: "parent", To: "child1", Kind: "contains", Sources: []string{"declared"}},
			{From: "parent", To: "child2", Kind: "contains", Sources: []string{"declared"}},
		},
	}
	m := NewMatcher(doc)
	cases := []struct {
		rel, candidate, subject string
		want                    bool
	}{
		{"relation:parent", "parent", "child1", true},
		{"relation:parent", "child1", "parent", false},
		{"relation:child", "child1", "parent", true},
		{"relation:child", "parent", "child1", false},
		{"relation:ancestor", "parent", "child1", true},
		{"relation:descendant", "child1", "parent", true},
		{"relation:descendant", "parent", "child1", false},
		{"relation:sibling", "child2", "child1", true},
		{"relation:sibling", "child1", "child1", false},
		{"relation:self", "parent", "parent", true},
	}
	for _, tc := range cases {
		sel, err := Compile(tc.rel, CtxCallForm, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if got := m.MatchNode(sel, tc.candidate, tc.subject); got != tc.want {
			t.Errorf("%s: candidate %s subject %s = %v, want %v", tc.rel, tc.candidate, tc.subject, got, tc.want)
		}
	}
}

// §7.4: go.anythingbutfunction excludes function AND method;
// go.init is a valid category (§7.4 catalog).
func TestGoAnythingButFunction(t *testing.T) {
	m := NewMatcher(&ir.IR{})
	sel, err := Compile("languagePrimitives.go.anythingbutfunction", CtxNodeTypeSelect, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for prim, want := range map[string]bool{
		"function": false, "method": false, "var": true, "init": true, "type": true,
	} {
		dv := DeclView{Decl: ir.Declaration{Name: "X", Primitive: prim}, File: "a.go", Language: "go"}
		if got := m.MatchDecl(sel, dv, ""); got != want {
			t.Errorf("go.anythingbutfunction vs %q = %v, want %v", prim, got, want)
		}
	}
	if _, err := Compile("languagePrimitives.go.init", CtxNodeTypeSelect, Options{}); err != nil {
		t.Errorf("go.init should compile: %v", err)
	}
	// TS keeps the §7.3 definition (function only).
	tsSel, err := Compile("languagePrimitives.ts.anythingbutfunction", CtxNodeTypeSelect, Options{})
	if err != nil {
		t.Fatal(err)
	}
	dv := DeclView{Decl: ir.Declaration{Name: "C", Primitive: "class"}, File: "a.ts", Language: "ts"}
	if !m.MatchDecl(tsSel, dv, "") {
		t.Error("ts.anythingbutfunction should match class")
	}
}

// §13.4: a "+" inside a quoted prop-path segment is not a term
// separator; prop scalars compare strings verbatim and other
// scalars by canonical JSON.
func TestQuotedPlusAndScalarCanon(t *testing.T) {
	doc := &ir.IR{
		Nodes: []ir.Node{{
			BackboneID: "decl:src/a.ts#X", Type: "Thing", File: "src/a.ts",
			Props: map[string]any{"a+b": float64(5), "s": "x+y", "ok": true, "n": nil},
		}},
	}
	m := NewMatcher(doc)
	cases := []struct {
		sel  string
		want bool
	}{
		{`prop:["a+b"]=5`, true},
		{`prop:["a+b"]=5.0`, false}, // canonical JSON of 5 is "5"
		{`prop:s=x+y`, false},     // unquoted + is a term separator: s=x then term y (invalid shape) -> compile error path below
		{`prop:ok=true`, true},
		{`prop:n=null`, true},
		{`Thing+prop:ok=true`, true},
	}
	for _, tc := range cases[:2] {
		sel, err := Compile(tc.sel, CtxCallForm, Options{})
		if err != nil {
			t.Fatalf("Compile(%q): %v", tc.sel, err)
		}
		if got := m.MatchNode(sel, "decl:src/a.ts#X", ""); got != tc.want {
			t.Errorf("%q match = %v, want %v", tc.sel, got, tc.want)
		}
	}
	for _, tc := range cases[3:] {
		sel, err := Compile(tc.sel, CtxCallForm, Options{})
		if err != nil {
			t.Fatalf("Compile(%q): %v", tc.sel, err)
		}
		if got := m.MatchNode(sel, "decl:src/a.ts#X", ""); got != tc.want {
			t.Errorf("%q match = %v, want %v", tc.sel, got, tc.want)
		}
	}
	// Unquoted + splits terms, so prop:s=x+y is two terms and the
	// second ("y") is malformed.
	if _, err := Compile(`prop:s=x+y`, CtxCallForm, Options{}); err == nil {
		t.Error("prop:s=x+y should not compile (bare + separates terms)")
	}
}

// §13.4: languagePrimitives terms match declarations — members via
// MatchDecl, node declarations via MatchNode.
func TestLangPrimMemberAndNodeMatching(t *testing.T) {
	doc := &ir.IR{
		Files: []ir.FileEntry{{
			Path: "src/a.go", Language: "go",
			Declarations: []ir.Declaration{
				{ID: "decl:src/a.go#handlers", Name: "handlers", Primitive: "var", BackboneID: "decl:src/a.go#handlers"},
				{ID: "decl:src/a.go#handlers.Run", Name: "handlers.Run", Primitive: "function", Member: true, Container: "handlers", BackboneID: "decl:src/a.go#handlers"},
			},
		}},
		Nodes: []ir.Node{{BackboneID: "decl:src/a.go#handlers", Type: "Thing", File: "src/a.go"}},
	}
	m := NewMatcher(doc)
	// Member declaration matches function.member.
	sel, err := Compile("languagePrimitives.go.function.member", CtxDeclSubject, Options{})
	if err != nil {
		t.Fatal(err)
	}
	dv, _ := m.Decl("decl:src/a.go#handlers.Run")
	if !m.MatchDecl(sel, dv, "") {
		t.Error("function.member should match the member declaration")
	}
	// Container node matches all.toplevel via its declaration;
	// var.toplevel is not a legal term (§13.4 placement modifiers
	// only with function/component/all).
	if _, err := Compile("languagePrimitives.go.var.toplevel", CtxCallForm, Options{}); err == nil {
		t.Error("var.toplevel should not compile")
	}
	selVar, err := Compile("languagePrimitives.go.all.toplevel", CtxCallForm, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !m.MatchNode(selVar, "decl:src/a.go#handlers", "") {
		t.Error("all.toplevel should match the container node by its declaration")
	}
	if m.MatchNode(sel, "decl:src/a.go#handlers", "") {
		t.Error("function.member must not match the container node (its declaration is a var)")
	}
}

func TestDartLanguagePrimitives(t *testing.T) {
	doc := &ir.IR{Files: []ir.FileEntry{{Path: "lib/a.dart", Language: "dart"}}}
	m := NewMatcher(doc)
	for _, raw := range []string{
		"languagePrimitives.dart.class",
		"languagePrimitives.dart.function.exported",
		"languagePrimitives.dart.mixin",
		"languagePrimitives.dart.reexport",
	} {
		if _, err := Compile(raw, CtxNodeTypeSelect, Options{}); err != nil {
			t.Errorf("Compile(%q): %v", raw, err)
		}
	}
	if _, err := Compile("languagePrimitives.dart.method", CtxNodeTypeSelect, Options{}); err == nil {
		t.Error("dart.method category should be rejected (no member declarations)")
	}
	sel, err := Compile("languagePrimitives.dart.class.exported", CtxNodeTypeSelect, Options{})
	if err != nil {
		t.Fatal(err)
	}
	pub := DeclView{Decl: ir.Declaration{Name: "Widget", Primitive: "class", Exported: true}, File: "lib/a.dart", Language: "dart"}
	priv := DeclView{Decl: ir.Declaration{Name: "_hidden", Primitive: "class"}, File: "lib/a.dart", Language: "dart"}
	if !m.MatchDecl(sel, pub, "") {
		t.Error("exported dart class should match")
	}
	if m.MatchDecl(sel, priv, "") {
		t.Error("unexported dart class should not match .exported")
	}
	cross := DeclView{Decl: ir.Declaration{Name: "Widget", Primitive: "class", Exported: true}, File: "a.go", Language: "go"}
	if m.MatchDecl(sel, cross, "") {
		t.Error("go class should not match dart selector")
	}
}
