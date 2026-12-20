package declmatch_test

import (
	"testing"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/declmatch"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/nodematch"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/selector"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/selindex"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
)

// Relations are relative to the subject over contains edges.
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
	m := selindex.Build(doc)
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
		sel, err := selector.Compile(tc.rel, selector.CtxCallForm, selector.Options{})
		if err != nil {
			t.Fatal(err)
		}
		if got := nodematch.Match(m, sel, tc.candidate, tc.subject); got != tc.want {
			t.Errorf("%s: candidate %s subject %s = %v, want %v", tc.rel, tc.candidate, tc.subject, got, tc.want)
		}
	}
}

// Go.anythingbutfunction excludes function AND method;
// go.init is a valid category.
func TestGoAnythingButFunction(t *testing.T) {
	m := selindex.Build(&ir.IR{})
	sel, err := selector.Compile("languagePrimitives.go.anythingbutfunction", selector.CtxNodeTypeSelect, selector.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for prim, want := range map[string]bool{
		"function": false, "method": false, "var": true, "init": true, "type": true,
	} {
		dv := selector.DeclView{Decl: ir.Declaration{Name: "X", Primitive: prim}, File: "a.go", Language: "go"}
		if got := declmatch.Match(m, sel, dv, ""); got != want {
			t.Errorf("go.anythingbutfunction vs %q = %v, want %v", prim, got, want)
		}
	}
	if _, err := selector.Compile("languagePrimitives.go.init", selector.CtxNodeTypeSelect, selector.Options{}); err != nil {
		t.Errorf("go.init should compile: %v", err)
	}
	// TS keeps the definition (function only).
	tsSel, err := selector.Compile("languagePrimitives.ts.anythingbutfunction", selector.CtxNodeTypeSelect, selector.Options{})
	if err != nil {
		t.Fatal(err)
	}
	dv := selector.DeclView{Decl: ir.Declaration{Name: "C", Primitive: "class"}, File: "a.ts", Language: "ts"}
	if !declmatch.Match(m, tsSel, dv, "") {
		t.Error("ts.anythingbutfunction should match class")
	}
}

// TS component matches functions the adapter flags as components;
// method and interface are not TS categories.
func TestTSCatalog(t *testing.T) {
	m := selindex.Build(&ir.IR{})
	sel, err := selector.Compile("languagePrimitives.ts.component", selector.CtxNodeTypeSelect, selector.Options{})
	if err != nil {
		t.Fatal(err)
	}
	comp := selector.DeclView{Decl: ir.Declaration{Name: "Card", Primitive: "function", Component: true}, File: "a.tsx", Language: "ts"}
	plain := selector.DeclView{Decl: ir.Declaration{Name: "card", Primitive: "function"}, File: "a.ts", Language: "ts"}
	if !declmatch.Match(m, sel, comp, "") || declmatch.Match(m, sel, plain, "") {
		t.Error("ts.component should match only component functions")
	}
	for _, cat := range []string{"method", "interface"} {
		if _, err := selector.Compile("languagePrimitives.ts."+cat, selector.CtxNodeTypeSelect, selector.Options{}); err == nil {
			t.Errorf("ts.%s should not compile", cat)
		}
	}
}

// A "+" inside a quoted prop-path segment is not a term
// separator; prop scalars compare strings verbatim and other
// scalars by canonical JSON.
func TestQuotedPlusAndScalarCanon(t *testing.T) {
	doc := &ir.IR{
		Nodes: []ir.Node{{
			BackboneID: "decl:src/a.ts#X", Type: "Thing", File: "src/a.ts",
			Props: map[string]any{"a+b": float64(5), "s": "x+y", "ok": true, "n": nil},
		}},
	}
	m := selindex.Build(doc)
	cases := []struct {
		sel  string
		want bool
	}{
		{`prop:["a+b"]=5`, true},
		{`prop:["a+b"]=5.0`, false}, // canonical JSON of 5 is "5"
		{`prop:s=x+y`, false},       // unquoted + is a term separator: s=x then term y (invalid shape) -> compile error path below
		{`prop:ok=true`, true},
		{`prop:n=null`, true},
		{`Thing+prop:ok=true`, true},
	}
	for _, tc := range cases[:2] {
		sel, err := selector.Compile(tc.sel, selector.CtxCallForm, selector.Options{})
		if err != nil {
			t.Fatalf("selector.Compile(%q): %v", tc.sel, err)
		}
		if got := nodematch.Match(m, sel, "decl:src/a.ts#X", ""); got != tc.want {
			t.Errorf("%q match = %v, want %v", tc.sel, got, tc.want)
		}
	}
	for _, tc := range cases[3:] {
		sel, err := selector.Compile(tc.sel, selector.CtxCallForm, selector.Options{})
		if err != nil {
			t.Fatalf("selector.Compile(%q): %v", tc.sel, err)
		}
		if got := nodematch.Match(m, sel, "decl:src/a.ts#X", ""); got != tc.want {
			t.Errorf("%q match = %v, want %v", tc.sel, got, tc.want)
		}
	}
	// Unquoted + splits terms, so prop:s=x+y is two terms and the
	// second ("y") is malformed.
	if _, err := selector.Compile(`prop:s=x+y`, selector.CtxCallForm, selector.Options{}); err == nil {
		t.Error("prop:s=x+y should not compile (bare + separates terms)")
	}
}

// languagePrimitives terms match declarations — members via
// declmatch, node declarations via nodematch.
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
	m := selindex.Build(doc)
	// Member declaration matches function.member.
	sel, err := selector.Compile("languagePrimitives.go.function.member", selector.CtxDeclSubject, selector.Options{})
	if err != nil {
		t.Fatal(err)
	}
	dv := selector.DeclView{Decl: doc.Files[0].Declarations[1], File: "src/a.go", Language: "go", BackboneID: "decl:src/a.go#handlers"}
	if !declmatch.Match(m, sel, dv, "") {
		t.Error("function.member should match the member declaration")
	}
	// Container node matches all.toplevel via its declaration;
	// var.toplevel is not a legal term (placement modifiers
	// only with function/component/all).
	if _, err := selector.Compile("languagePrimitives.go.var.toplevel", selector.CtxCallForm, selector.Options{}); err == nil {
		t.Error("var.toplevel should not compile")
	}
	selVar, err := selector.Compile("languagePrimitives.go.all.toplevel", selector.CtxCallForm, selector.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !nodematch.Match(m, selVar, "decl:src/a.go#handlers", "") {
		t.Error("all.toplevel should match the container node by its declaration")
	}
	if nodematch.Match(m, sel, "decl:src/a.go#handlers", "") {
		t.Error("function.member must not match the container node (its declaration is a var)")
	}
}

func TestDartLanguagePrimitives(t *testing.T) {
	doc := &ir.IR{Files: []ir.FileEntry{{Path: "lib/a.dart", Language: "dart"}}}
	m := selindex.Build(doc)
	for _, raw := range []string{
		"languagePrimitives.dart.class",
		"languagePrimitives.dart.function.exported",
		"languagePrimitives.dart.mixin",
		"languagePrimitives.dart.reexport",
	} {
		if _, err := selector.Compile(raw, selector.CtxNodeTypeSelect, selector.Options{}); err != nil {
			t.Errorf("selector.Compile(%q): %v", raw, err)
		}
	}
	if _, err := selector.Compile("languagePrimitives.dart.method", selector.CtxNodeTypeSelect, selector.Options{}); err == nil {
		t.Error("dart.method category should be rejected (no member declarations)")
	}
	sel, err := selector.Compile("languagePrimitives.dart.class.exported", selector.CtxNodeTypeSelect, selector.Options{})
	if err != nil {
		t.Fatal(err)
	}
	pub := selector.DeclView{Decl: ir.Declaration{Name: "Widget", Primitive: "class", Exported: true}, File: "lib/a.dart", Language: "dart"}
	priv := selector.DeclView{Decl: ir.Declaration{Name: "_hidden", Primitive: "class"}, File: "lib/a.dart", Language: "dart"}
	if !declmatch.Match(m, sel, pub, "") {
		t.Error("exported dart class should match")
	}
	if declmatch.Match(m, sel, priv, "") {
		t.Error("unexported dart class should not match .exported")
	}
	cross := selector.DeclView{Decl: ir.Declaration{Name: "Widget", Primitive: "class", Exported: true}, File: "a.go", Language: "go"}
	if declmatch.Match(m, sel, cross, "") {
		t.Error("go class should not match dart selector")
	}
}
