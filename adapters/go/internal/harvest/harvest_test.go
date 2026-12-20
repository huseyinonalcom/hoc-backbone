package harvest

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Scope Abs paths in slash form (as scan produces) must still match
// loader-native file names on Windows; otherwise every file is
// skipped as build-constraints.
func TestHarvestSlashScopePaths(t *testing.T) {
	root := t.TempDir()
	writeFix(t, root, "go.mod", "module example.com/fix\n\ngo 1.24\n")
	writeFix(t, root, "internal/app/app.go", `
package app

func Run() {}
`)
	slashRoot := filepath.ToSlash(root)
	scope := []FileInput{
		{Rel: "internal/app/app.go", Abs: slashRoot + "/internal/app/app.go"},
	}
	res, err := Harvest(slashRoot, scope, Settings{})
	if err != nil {
		t.Fatal(err)
	}
	for _, rec := range res.Files {
		if rec.Path != "internal/app/app.go" {
			continue
		}
		if rec.Skipped != "" {
			t.Fatalf("slash scope file skipped: %q", rec.Skipped)
		}
		if len(rec.Declarations) == 0 {
			t.Fatalf("slash scope file has no declarations")
		}
		break
	}

	// Windows only: scope Abs case may differ from the root argument's
	// case (scan canonicalizes). The loader Dir must follow the scope.
	if runtime.GOOS != "windows" {
		return
	}
	mixed := filepath.Join(root, "internal/app/app.go")
	mixed = strings.Replace(mixed, "internal", "INTERNAL", 1)
	res2, err := Harvest(root, []FileInput{{Rel: "internal/app/app.go", Abs: mixed}}, Settings{})
	if err != nil {
		t.Fatal(err)
	}
	for _, rec := range res2.Files {
		if rec.Path != "internal/app/app.go" {
			continue
		}
		if len(rec.Declarations) == 0 {
			t.Fatalf("case-mismatched scope file has no declarations (skipped=%q)", rec.Skipped)
		}
		return
	}
	t.Fatal("no record for internal/app/app.go (case run)")
}

// A nested module without a go.work loads from inside itself, so
// neither module's packages fail with "main module does not contain".
func TestHarvestMultiModule(t *testing.T) {
	root := t.TempDir()
	writeFix(t, root, "go.mod", "module example.com/app\n\ngo 1.24\n")
	writeFix(t, root, "internal/app/app.go", "package app\n\nfunc Run() {}\n")
	writeFix(t, root, "lib/go.mod", "module example.com/lib\n\ngo 1.24\n")
	writeFix(t, root, "lib/pkg/pkg.go", "package pkg\n\nfunc Do() {}\n")
	scope := []FileInput{
		{Rel: "internal/app/app.go", Abs: filepath.Join(root, "internal/app/app.go")},
		{Rel: "lib/pkg/pkg.go", Abs: filepath.Join(root, "lib/pkg/pkg.go")},
	}
	res, err := Harvest(root, scope, Settings{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range res.Diags {
		t.Errorf("unexpected diagnostic %s: %s", d.ID, d.Detail)
	}
	got := map[string]string{}
	for _, p := range res.Packages {
		got[p.Path] = p.ImportPath
	}
	want := map[string]string{"internal/app": "example.com/app/internal/app", "lib/pkg": "example.com/lib/pkg"}
	for dir, ip := range want {
		if got[dir] != ip {
			t.Errorf("package %s: import path %q, want %q", dir, got[dir], ip)
		}
	}
	for _, f := range res.Files {
		if f.Skipped != "" || len(f.Declarations) == 0 {
			t.Errorf("file %s: skipped=%q declarations=%d", f.Path, f.Skipped, len(f.Declarations))
		}
	}
}

func writeFix(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T) (string, []FileInput) {
	t.Helper()
	root := t.TempDir()
	writeFix(t, root, "go.mod", "module example.com/fix\n\ngo 1.24\n")
	writeFix(t, root, "internal/bb/bb.go", `
package bb

type In struct {
	ID         string
	Effect     string
	Validators []*Validator
	Handler    func()
}

type Vin struct{ Title string }

type Fn struct{}
type Validator struct{}

func DefineFunctionality(in In) *Fn          { return &Fn{} }
func DefineValidator(in Vin) *Validator      { return &Validator{} }
func DefineDBFunction(in DBIn) *DBFunction   { return &DBFunction{} }
type DBIn struct{ Title, Effect string }
type DBFunction struct{}
`)
	writeFix(t, root, "internal/core/core.go", `
package core

func FormatPrice() string { return "x" }
func helper() string      { return FormatPrice() }
`)
	writeFix(t, root, "internal/features/billing/plans/plans.go", `
package plans

import (
	"example.com/fix/internal/bb"
	"example.com/fix/internal/core"
)

var Fn = bb.DefineFunctionality(bb.In{
	ID:     "billing.plans",
	Effect: "read",
	Validators: []*bb.Validator{
		bb.DefineValidator(bb.Vin{Title: "Pass"}),
	},
	Handler: handler,
})

func handler() {
	_ = core.FormatPrice()
	_ = core.Helper2()
}
`)
	writeFix(t, root, "internal/core/extra.go", `
package core

func Helper2() string { return helper() }
`)
	scope := []FileInput{
		{Rel: "internal/bb/bb.go", Abs: filepath.Join(root, "internal/bb/bb.go")},
		{Rel: "internal/core/core.go", Abs: filepath.Join(root, "internal/core/core.go")},
		{Rel: "internal/core/extra.go", Abs: filepath.Join(root, "internal/core/extra.go")},
		{Rel: "internal/features/billing/plans/plans.go", Abs: filepath.Join(root, "internal/features/billing/plans/plans.go")},
	}
	return root, scope
}

func TestHarvestFixture(t *testing.T) {
	root, scope := fixture(t)
	res, err := Harvest(root, scope, Settings{
		TrackedTypes: []TrackedType{
			{Type: "Fn", NodeType: "Functionality"},
			{Type: "Validator", NodeType: "Validator"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Diags) != 0 {
		t.Fatalf("diags: %+v", res.Diags)
	}
	var plansRecPath string
	byPath := map[string]int{}
	for i, f := range res.Files {
		byPath[f.Path] = i
		if f.Path == "internal/features/billing/plans/plans.go" {
			plansRecPath = f.Path
		}
	}
	idx, ok := byPath["internal/features/billing/plans/plans.go"]
	if !ok {
		t.Fatalf("plans file missing; files=%v", byPath)
	}
	_ = plansRecPath
	plans := res.Files[idx]
	declByName := map[string]int{}
	for i, d := range plans.Declarations {
		declByName[d.Name] = i
	}
	fnIdx, ok := declByName["Fn"]
	if !ok {
		t.Fatalf("Fn decl missing: %v", declByName)
	}
	fnDecl := plans.Declarations[fnIdx]
	if fnDecl.Primitive != "node" || fnDecl.Tracked == nil || fnDecl.Tracked.List != "trackedTypes" {
		t.Fatalf("Fn decl: %+v", fnDecl)
	}
	props, ok := fnDecl.Props.(map[string]any)
	if !ok {
		t.Fatalf("Fn props type %T: %#v", fnDecl.Props, fnDecl.Props)
	}
	if props["ID"] != "billing.plans" || props["Effect"] != "read" {
		t.Fatalf("props ID/Effect: %#v", props)
	}
	validators, ok := props["Validators"].([]any)
	if !ok || len(validators) != 1 {
		t.Fatalf("Validators: %#v", props["Validators"])
	}
	v0, ok := validators[0].(map[string]any)
	if !ok || v0["$expr"] != "node" {
		t.Fatalf("Validators[0]: %#v", validators[0])
	}
	handlerExpr, ok := props["Handler"].(map[string]any)
	if !ok || handlerExpr["$expr"] != "ref" {
		t.Fatalf("Handler: %#v", props["Handler"])
	}
	// R5 binding: handler func referenced once in props.
	hIdx, ok := declByName["handler"]
	if !ok {
		t.Fatalf("handler decl missing: %v", declByName)
	}
	hDecl := plans.Declarations[hIdx]
	if hDecl.BoundTo != fnDecl.Name && hDecl.BoundTo == "" {
		t.Fatalf("handler BoundTo = %q, want Fn decl", hDecl.BoundTo)
	}
	if hDecl.BoundTo == "" {
		t.Fatalf("handler not bound: %+v", hDecl)
	}
	// References: FormatPrice call inside handler.
	found := false
	for _, r := range plans.References {
		if r.From == "handler" && r.To == "decl:internal/core/core.go#FormatPrice" && r.Via == "call" {
			found = true
		}
	}
	if !found {
		t.Fatalf("FormatPrice reference missing: %+v", plans.References)
	}
	// Imports: core import resolved to its directory.
	foundImport := false
	for _, imp := range res.Imports {
		if imp.File == "internal/features/billing/plans/plans.go" && imp.Specifier == "example.com/fix/internal/core" {
			if imp.Resolved != "internal/core" {
				t.Fatalf("import resolved = %q", imp.Resolved)
			}
			foundImport = true
		}
	}
	if !foundImport {
		t.Fatalf("imports: %+v", res.Imports)
	}
	// Packages recorded.
	if len(res.Packages) == 0 {
		t.Fatal("no package records")
	}
}

// Signature tracking: tracked types synthesize constructors for
// every matching function; propsArg is the first struct parameter.
// init() is the init category, deduplicated init@2;
// A lone import's range includes the keyword; member ranges
// are the keyed elements including unkeyed fields.
func TestHarvestInitImportAndMemberRanges(t *testing.T) {
	root := t.TempDir()
	writeFix(t, root, "go.mod", "module example.com/fix\n\ngo 1.24\n")
	writeFix(t, root, "internal/app/app.go", `package app

import "fmt"

type handlers struct {
	Run func()
}

var h = handlers{Run: func() {}}
var h2 = handlers{func() {}}

func init() { _ = fmt.Sprint() }
func init() {}
`)
	scope := []FileInput{
		{Rel: "internal/app/app.go", Abs: filepath.Join(root, "internal/app/app.go")},
	}
	res, err := Harvest(root, scope, Settings{})
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]int{} // name -> index into decls
	var decls []struct {
		Name, Prim string
		Start      [2]int
	}
	for _, rec := range res.Files {
		for _, d := range rec.Declarations {
			_ = byName
			decls = append(decls, struct {
				Name, Prim string
				Start      [2]int
			}{d.Name, d.Primitive, d.Range.Start})
		}
	}
	find := func(name string) (prim string, start [2]int, ok bool) {
		for _, d := range decls {
			if d.Name == name {
				return d.Prim, d.Start, true
			}
		}
		return "", [2]int{}, false
	}
	if p, _, ok := find("init"); !ok || p != "init" {
		t.Errorf("init primitive = %q (found=%v), want init", p, ok)
	}
	if p, _, ok := find("init@2"); !ok || p != "init" {
		t.Errorf("second init primitive = %q (found=%v), want init@2/init", p, ok)
	}
	// Lone import: range starts at the keyword (col 1), not the path.
	if _, st, ok := find("import:fmt"); !ok || st[1] != 1 {
		t.Errorf("import range start = %v (found=%v), want col 1", st, ok)
	}
	// Members: keyed and unkeyed forms both exist, and the
	// keyed member's range starts at the key, not the func keyword:
	// `var h = handlers{Run: func() {}}` — "Run" starts at col 18.
	if _, st, ok := find("h.Run"); !ok {
		t.Errorf("keyed member h.Run missing in %v", decls)
	} else if st[1] != 18 {
		t.Errorf("h.Run range start = %v, want col 18 (keyed element)", st)
	}
	if _, _, ok := find("h2.Run"); !ok {
		t.Errorf("unkeyed member h2.Run missing in %v", decls)
	}
}

// A composite literal of a tracked type is not a node (calls
// only); alias result types match via Unalias; a same-named method
// is not a constructor.
func TestHarvestTrackedCallRules(t *testing.T) {
	root := t.TempDir()
	writeFix(t, root, "go.mod", "module example.com/fix\n\ngo 1.24\n")
	writeFix(t, root, "internal/define/define.go", `
package define

type Thing struct{}
type Alias = *Thing

func MakeAlias() Alias { return &Thing{} }

type Maker struct{}

func (Maker) MakeAlias() Alias { return &Thing{} }
`)
	writeFix(t, root, "internal/app/app.go", `
package app

import "example.com/fix/internal/define"

var A = define.MakeAlias()
var B = define.Maker{}.MakeAlias()
var C = define.Thing{}
`)
	scope := []FileInput{
		{Rel: "internal/define/define.go", Abs: filepath.Join(root, "internal/define/define.go")},
		{Rel: "internal/app/app.go", Abs: filepath.Join(root, "internal/app/app.go")},
	}
	res, err := Harvest(root, scope, Settings{
		TrackedTypes: []TrackedType{{Type: "Thing", NodeType: "Thing"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	prim := map[string]string{}
	for _, rec := range res.Files {
		if rec.Path != "internal/app/app.go" {
			continue
		}
		for _, d := range rec.Declarations {
			prim[d.Name] = d.Primitive
		}
	}
	if prim["A"] != "node" {
		t.Errorf("A (alias-returning call) = %q, want node", prim["A"])
	}
	if prim["B"] == "node" {
		t.Errorf("B (same-named method call) must not be a node, got node")
	}
	if prim["C"] == "node" {
		t.Errorf("C (composite literal) must not be a node, got node")
	}
}

// Unary minus on a numeric literal is plain; integers
// outside ±2^53 are bigint $exprs, never plain floats.
func TestHarvestPropsNumericLiterals(t *testing.T) {
	root := t.TempDir()
	writeFix(t, root, "go.mod", "module example.com/fix\n\ngo 1.24\n")
	writeFix(t, root, "internal/define/define.go", `
package define

type Thing struct{}
type In struct {
	Neg  int
	Pos  int
	Big  int64
	NegF float64
}

func Make(in In) *Thing { return &Thing{} }
`)
	writeFix(t, root, "internal/app/app.go", `
package app

import "example.com/fix/internal/define"

var A = define.Make(define.In{Neg: -5, Pos: 7, Big: 9007199254740993, NegF: -1.5})
`)
	scope := []FileInput{
		{Rel: "internal/define/define.go", Abs: filepath.Join(root, "internal/define/define.go")},
		{Rel: "internal/app/app.go", Abs: filepath.Join(root, "internal/app/app.go")},
	}
	res, err := Harvest(root, scope, Settings{
		TrackedTypes: []TrackedType{{Type: "Thing", NodeType: "Thing"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var props map[string]any
	for _, rec := range res.Files {
		for _, d := range rec.Declarations {
			if d.Name == "A" {
				props, _ = d.Props.(map[string]any)
			}
		}
	}
	if props == nil {
		t.Fatalf("no props for A in %+v", res.Files)
	}
	if props["Neg"] != float64(-5) {
		t.Errorf("Neg = %#v, want plain -5 (unary minus)", props["Neg"])
	}
	if props["Pos"] != float64(7) {
		t.Errorf("Pos = %#v, want plain 7", props["Pos"])
	}
	if props["NegF"] != float64(-1.5) {
		t.Errorf("NegF = %#v, want plain -1.5", props["NegF"])
	}
	big, ok := props["Big"].(map[string]any)
	if !ok || big["$expr"] != "bigint" {
		t.Errorf("Big = %#v, want bigint $expr (outside ±2^53)", props["Big"])
	}
}

// A method call in props is a call $expr whose ref resolves
// through Selections (Uses has no entry for method values).
func TestHarvestPropsMethodCalleeRef(t *testing.T) {
	root := t.TempDir()
	writeFix(t, root, "go.mod", "module example.com/fix\n\ngo 1.24\n")
	writeFix(t, root, "internal/define/define.go", `
package define

type Thing struct{}
type In struct{ V any }

func Make(in In) *Thing { return &Thing{} }

type Helper struct{}

func (Helper) M() string { return "" }
`)
	writeFix(t, root, "internal/app/app.go", `
package app

import "example.com/fix/internal/define"

var A = define.Make(define.In{V: define.Helper{}.M()})
`)
	scope := []FileInput{
		{Rel: "internal/define/define.go", Abs: filepath.Join(root, "internal/define/define.go")},
		{Rel: "internal/app/app.go", Abs: filepath.Join(root, "internal/app/app.go")},
	}
	res, err := Harvest(root, scope, Settings{
		TrackedTypes: []TrackedType{{Type: "Thing", NodeType: "Thing"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var props map[string]any
	for _, rec := range res.Files {
		for _, d := range rec.Declarations {
			if d.Name == "A" {
				props, _ = d.Props.(map[string]any)
			}
		}
	}
	v, ok := props["V"].(map[string]any)
	if !ok {
		t.Fatalf("V = %#v, want $expr map", props["V"])
	}
	if v["$expr"] != "call" {
		t.Errorf("V $expr = %v, want call", v["$expr"])
	}
	ref, _ := v["ref"].(string)
	if !strings.Contains(ref, "#Helper.M") {
		t.Errorf("V ref = %q, want method decl ref #Helper.M (Selections lookup)", ref)
	}
}

// Fields and typeArgs: a struct type declaration lists its
// exported fields with tags, and an explicitly instantiated call in
// props carries a ref $expr per type argument.
func TestHarvestFieldsAndTypeArgs(t *testing.T) {
	root := t.TempDir()
	writeFix(t, root, "go.mod", "module example.com/fix\n\ngo 1.24\n")
	writeFix(t, root, "internal/define/define.go", `
package define

type Thing struct{}
type Schema struct{}
type In struct{ Schema Schema }

func Make(in In) *Thing   { return &Thing{} }
func SchemaOf[T any]() Schema { return Schema{} }
`)
	writeFix(t, root, "internal/app/app.go", `
package app

import "example.com/fix/internal/define"

type Base struct{ Tenant string }

type Input struct {
	Base
	ID, Name string `+"`json:\"name,omitempty\" db:\"n\"`"+`
	Count    *int
	hidden   bool
}

var A = define.Make(define.In{Schema: define.SchemaOf[Input]()})
`)
	scope := []FileInput{
		{Rel: "internal/define/define.go", Abs: filepath.Join(root, "internal/define/define.go")},
		{Rel: "internal/app/app.go", Abs: filepath.Join(root, "internal/app/app.go")},
	}
	res, err := Harvest(root, scope, Settings{
		TrackedTypes: []TrackedType{{Type: "Thing", NodeType: "Thing"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var props map[string]any
	var fields []string
	for _, rec := range res.Files {
		for _, d := range rec.Declarations {
			switch d.Name {
			case "A":
				props, _ = d.Props.(map[string]any)
			case "Input":
				for _, f := range d.Fields {
					fields = append(fields, f.Name+":"+f.Type+":"+f.Tags["json"]+":"+f.Tags["db"])
				}
			}
		}
	}
	want := []string{"Base:Base::", "ID:string:name,omitempty:n", "Name:string:name,omitempty:n", "Count:*int::"}
	if strings.Join(fields, "|") != strings.Join(want, "|") {
		t.Errorf("Input fields = %v, want %v", fields, want)
	}
	schema, _ := props["Schema"].(map[string]any)
	args, _ := schema["typeArgs"].([]any)
	if len(args) != 1 {
		t.Fatalf("Schema typeArgs = %#v, want one entry", schema["typeArgs"])
	}
	arg, _ := args[0].(map[string]any)
	if arg["$expr"] != "ref" || arg["ref"] != "decl:internal/app/app.go#Input" || arg["text"] != "Input" {
		t.Errorf("typeArgs[0] = %#v, want ref to decl:internal/app/app.go#Input", arg)
	}
}

// Rule 3: V[i].F / V[k].F with a constant index resolve to
// the like-named member of that element, not an overwritten sibling.
func TestHarvestMemberIndexRefs(t *testing.T) {
	root := t.TempDir()
	writeFix(t, root, "go.mod", "module example.com/fix\n\ngo 1.24\n")
	writeFix(t, root, "internal/app/app.go", `package app

type H struct{ Run func() }

var hs = []H{{Run: func() { targetA() }}, {Run: func() { targetB() }}}
var m = map[string]H{"x": {Run: func() { targetA() }}}

func use() {
	hs[1].Run()
	m["x"].Run()
	hs[0].Run()
}

func targetA() {}
func targetB() {}
`)
	scope := []FileInput{{Rel: "internal/app/app.go", Abs: filepath.Join(root, "internal/app/app.go")}}
	res, err := Harvest(root, scope, Settings{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 1 {
		t.Fatalf("files: %+v", res.Files)
	}
	refs := res.Files[0].References
	byFromTo := map[string]bool{}
	for _, r := range refs {
		byFromTo[r.From+"->"+r.To] = true
	}
	memberID := func(name string) string { return "decl:internal/app/app.go#" + name }
	for _, want := range []string{
		// Rule 3: use() reaches each distinct element's member.
		"use->" + memberID("hs[1].Run"),
		"use->" + memberID("hs[0].Run"),
		"use->" + memberID("m[x].Run"),
		// Member bodies are attributed from the member itself.
		"hs[1].Run->" + memberID("targetB"),
		"hs[0].Run->" + memberID("targetA"),
		"m[x].Run->" + memberID("targetA"),
	} {
		if !byFromTo[want] {
			t.Errorf("missing ref %s in %v", want, byFromTo)
		}
	}
	// Exactly one member target per use() call site: three distinct
	// members, never the same element twice.
	calls := 0
	for k := range byFromTo {
		if len(k) > 5 && k[:5] == "use->" {
			calls++
		}
	}
	if calls != 3 {
		t.Errorf("use() member refs = %d, want 3 distinct: %v", calls, byFromTo)
	}
}

func TestHarvestTrackedTypes(t *testing.T) {
	root := t.TempDir()
	writeFix(t, root, "go.mod", "module example.com/fix\n\ngo 1.24\n")
	writeFix(t, root, "internal/define/define.go", `
package define

type Thing struct{}
type ThingInput struct{ ID string }

func Make(n int, in ThingInput) *Thing { return &Thing{} }
func Make2(in ThingInput) *Thing       { return &Thing{} }
func Other() string                    { return "" }
`)
	writeFix(t, root, "internal/app/app.go", `
package app

import "example.com/fix/internal/define"

var A = define.Make(1, define.ThingInput{ID: "a.one"})
var B = define.Make2(define.ThingInput{ID: "b.two"})
`)
	scope := []FileInput{
		{Rel: "internal/define/define.go", Abs: filepath.Join(root, "internal/define/define.go")},
		{Rel: "internal/app/app.go", Abs: filepath.Join(root, "internal/app/app.go")},
	}
	res, err := Harvest(root, scope, Settings{
		TrackedTypes: []TrackedType{{Type: "Thing", NodeType: "Thing"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	nodes := map[string]map[string]any{}
	for _, rec := range res.Files {
		if rec.Path != "internal/app/app.go" {
			continue
		}
		for _, d := range rec.Declarations {
			if d.Primitive != "node" {
				continue
			}
			props, _ := d.Props.(map[string]any)
			nodes[d.Name] = props
		}
	}
	if len(nodes) != 2 {
		t.Fatalf("tracked nodes = %v, want A and B", nodes)
	}
	if nodes["A"]["ID"] != "a.one" {
		t.Fatalf("A props (propsArg inference): %#v", nodes["A"])
	}
	if nodes["B"]["ID"] != "b.two" {
		t.Fatalf("B props: %#v", nodes["B"])
	}
	// Qualified form with pointer marker matches only *Thing results.
	res2, err := Harvest(root, scope, Settings{
		TrackedTypes: []TrackedType{{Type: "*example.com/fix/internal/define.Thing", NodeType: "Thing"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, rec := range res2.Files {
		for _, d := range rec.Declarations {
			if d.Primitive == "node" {
				count++
			}
		}
	}
	if count != 2 {
		t.Fatalf("qualified tracked nodes = %d, want 2", count)
	}
}
