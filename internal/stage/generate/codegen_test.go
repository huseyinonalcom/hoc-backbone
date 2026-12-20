package generate

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
)

func write(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func ref(id, text string) map[string]any {
	return map[string]any{"$expr": "ref", "ref": id, "text": text}
}

// docFixture: two functionalities of one feature; list has an input
// type with two fields, admin is platform-admin only.
func docFixture(fields []ir.Field) *ir.IR {
	rng := ir.Range{Start: ir.Pos{1, 1}, End: ir.Pos{1, 2}}
	return &ir.IR{
		Files: []ir.FileEntry{{
			Path: "app/feature.go",
			Declarations: []ir.Declaration{
				{ID: "decl:app/feature.go#ListInput", Name: "ListInput", Primitive: "type", Fields: fields},
			},
		}},
		Nodes: []ir.Node{
			{BackboneID: "decl:app/feature.go#Billing", Type: "Feature", File: "app/feature.go", Range: rng,
				Props: map[string]any{"Title": "Billing & Plans"}},
			{BackboneID: "decl:app/list.go#Fn", Type: "Functionality", File: "app/list.go", Range: rng,
				Props: map[string]any{
					"ID": "billing.list", "Title": "List plans",
					"Feature": ref("decl:app/feature.go#Billing", "feature.Billing"),
					"ACL":     map[string]any{"Roles": []any{"member", "owner"}},
					"Input":   ref("decl:app/feature.go#ListInput", "ListInput"),
				}},
			{BackboneID: "decl:app/admin.go#Fn", Type: "Functionality", File: "app/admin.go", Range: rng,
				Props: map[string]any{
					"ID": "billing.admin", "Title": "Admin",
					"Feature": ref("decl:app/feature.go#Billing", "feature.Billing"),
					"ACL":     map[string]any{"Roles": []any{"superadmin"}},
				}},
		},
	}
}

func docConfig() *config.Config {
	return &config.Config{
		NodeTypes: map[string]config.NodeTypeLeaf{
			"Feature": {Type: "Feature"}, "Functionality": {Type: "Functionality"},
		},
		Codegen: &config.Codegen{
			GlobalConfig: &config.CodegenGlobal{TokenShape: &config.TokenShape{Start: "{{", End: "}}"}},
			Generators: []config.Generator{{
				ID:       "fn-docs",
				Subject:  &config.Subject{One: "Functionality"},
				Where:    &config.Predicate{Not: &config.Predicate{Operand: "node.props.ACL.Roles", Op: "contains", Value: config.JSON(`"superadmin"`)}},
				Template: "templates/fn.md",
				Output:   "docs/{{feature}}/{{node.props.ID}}.md",
				Fill:     &config.FillMarkers{Start: "<!-- fill {{key}} -->", End: "<!-- /fill -->"},
				Unfilled: emptyOrDefault(),
				Tokens: map[string]config.Token{
					"feature": {Path: "node.props.Feature.props.Title", Transform: "slug"},
					"roles":   {Path: "node.props.ACL.Roles", Join: strp(" | "), Empty: strp("public")},
				},
				Source: "backbone.config.mts#default",
			}},
		},
	}
}

func strp(s string) *string { return &s }

// emptyOrDefault reports regions that are empty or still the default.
func emptyOrDefault() *config.Predicate {
	return &config.Predicate{AnyOf: []config.Predicate{
		{Operand: "fill.content", Op: "equals", Value: config.JSON(`""`)},
		{Operand: "fill.content", Op: "equals", Value: config.JSON(`{"$ref":"fill.default"}`)},
	}}
}

const fnTemplate = `# {{node.props.Title}}

Roles: {{roles}}

{{fill "summary"}}_Describe {{node.props.ID}}._{{/fill}}

## Input
{{#each node.props.Input.fields}}
- {{value.name}} ({{value.type}}): {{fill "input." value.name}}{{/fill}}
{{/each}}
`

func codes(results []ir.Result) []string {
	var out []string
	for _, r := range results {
		out = append(out, r.Code+" "+r.File)
	}
	sort.Strings(out)
	return out
}

func TestGenerateSkeletonFillAndStale(t *testing.T) {
	root := t.TempDir()
	write(t, root, "templates/fn.md", fnTemplate)
	fields := []ir.Field{{Name: "Page", Type: "int"}, {Name: "Query", Type: "string"}}
	cfg := docConfig()
	out := "docs/billing-plans/billing.list.md"

	res, err := Run(Input{Root: root, Doc: docFixture(fields), Cfg: cfg})
	if err != nil {
		t.Fatal(err)
	}
	if got := codes(res); strings.Join(got, ",") != CodeMissing+" app/list.go" {
		t.Fatalf("before writing = %v, want one missing result for app/list.go (admin is filtered by where)", got)
	}

	res, err = Run(Input{Root: root, Doc: docFixture(fields), Cfg: cfg, Write: true})
	if err != nil {
		t.Fatal(err)
	}
	want := `# List plans

Roles: member | owner

<!-- fill summary -->_Describe billing.list._<!-- /fill -->

## Input

- Page (int): <!-- fill input.Page --><!-- /fill -->

- Query (string): <!-- fill input.Query --><!-- /fill -->

`
	if got := read(t, root, out); got != want {
		t.Fatalf("skeleton:\n%s\nwant:\n%s", got, want)
	}
	if got := codes(res); len(got) != 3 || !strings.HasPrefix(got[0], CodeUnfilled) {
		t.Fatalf("write results = %v, want three unfilled regions", got)
	}

	// Fill two regions; a new field makes the file stale, and writing adds
	// its region while keeping the written text.
	filled := strings.Replace(read(t, root, out), "_Describe billing.list._", "Lists the plans.", 1)
	filled = strings.Replace(filled, "<!-- fill input.Page --><!-- /fill -->", "<!-- fill input.Page -->Page number.<!-- /fill -->", 1)
	write(t, root, out, filled)
	fields = append(fields, ir.Field{Name: "Sort", Type: "string"})
	res, err = Run(Input{Root: root, Doc: docFixture(fields), Cfg: cfg})
	if err != nil {
		t.Fatal(err)
	}
	if got := codes(res); strings.Join(got, ",") != CodeStale+" "+out+","+CodeUnfilled+" "+out {
		t.Fatalf("after adding a field = %v, want stale + unfilled Query", got)
	}
	if _, err := Run(Input{Root: root, Doc: docFixture(fields), Cfg: cfg, Write: true}); err != nil {
		t.Fatal(err)
	}
	got := read(t, root, out)
	for _, s := range []string{"Lists the plans.", "Page number.", "<!-- fill input.Sort --><!-- /fill -->"} {
		if !strings.Contains(got, s) {
			t.Errorf("merged output lacks %q:\n%s", s, got)
		}
	}
}

// unfilledKeys lists the fill keys reported unfilled, sorted.
func unfilledKeys(results []ir.Result) []string {
	var out []string
	for _, r := range results {
		if r.Code != CodeUnfilled {
			continue
		}
		if i, j := strings.Index(r.Message, "'"), strings.LastIndex(r.Message, "'"); i >= 0 && j > i {
			out = append(out, r.Message[i+1:j])
		}
	}
	sort.Strings(out)
	return out
}

func TestGenerateUnfilledPredicate(t *testing.T) {
	root := t.TempDir()
	write(t, root, "templates/fn.md", fnTemplate)
	fields := []ir.Field{{Name: "Page", Type: "int"}, {Name: "Query", Type: "string"}, {Name: "Sort", Type: "string"}}
	out := "docs/billing-plans/billing.list.md"
	cfg := docConfig()
	if _, err := Run(Input{Root: root, Doc: docFixture(fields), Cfg: cfg, Write: true}); err != nil {
		t.Fatal(err)
	}
	text := read(t, root, out)
	text = strings.Replace(text, "<!-- fill input.Page --><!-- /fill -->", "<!-- fill input.Page --> TODO: explain <!-- /fill -->", 1)
	text = strings.Replace(text, "<!-- fill input.Sort --><!-- /fill -->", "<!-- fill input.Sort -->Sort order.<!-- /fill -->", 1)
	write(t, root, out, text)

	// Empty or still the default text.
	res, err := Run(Input{Root: root, Doc: docFixture(fields), Cfg: cfg})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(unfilledKeys(res), ","); got != "input.Query,summary" {
		t.Fatalf("empty-or-default unfilled = %s, want input.Query,summary", got)
	}

	// Without a predicate nothing is unfilled.
	cfg.Codegen.Generators[0].Unfilled = nil
	if res, err = Run(Input{Root: root, Doc: docFixture(fields), Cfg: cfg}); err != nil {
		t.Fatal(err)
	}
	if got := unfilledKeys(res); len(got) != 0 {
		t.Fatalf("no predicate: unfilled = %v, want none", got)
	}

	// Only input regions containing TODO.
	cfg.Codegen.Generators[0].Unfilled = &config.Predicate{AllOf: []config.Predicate{
		{Operand: "fill.key", Op: "matches", Value: config.JSON(`{"regex":"^input\\."}`)},
		{Operand: "fill.content", Op: "matches", Value: config.JSON(`{"regex":"TODO"}`)},
	}}
	if res, err = Run(Input{Root: root, Doc: docFixture(fields), Cfg: cfg}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(unfilledKeys(res), ","); got != "input.Page" {
		t.Fatalf("TODO-in-input unfilled = %s, want input.Page", got)
	}

	// Paths compare with paths, and node roots are available.
	cfg.Codegen.Generators[0].Unfilled = &config.Predicate{AllOf: []config.Predicate{
		{Operand: "fill.content", Op: "equals", Value: config.JSON(`{"$ref":"fill.default"}`)},
		{Operand: "node.props.ID", Op: "equals", Value: config.JSON(`"billing.list"`)},
	}}
	if res, err = Run(Input{Root: root, Doc: docFixture(fields), Cfg: cfg}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(unfilledKeys(res), ","); got != "input.Query,summary" {
		t.Fatalf("$ref unfilled = %s, want input.Query,summary", got)
	}

	cfg.Codegen.Generators[0].Unfilled = &config.Predicate{Operand: "edge.kind", Op: "exists"}
	if _, err := Run(Input{Root: root, Doc: docFixture(fields), Cfg: cfg}); err == nil || !strings.Contains(err.Error(), "invalid unfilled predicate") {
		t.Fatalf("edge root: err = %v, want invalid unfilled predicate", err)
	}
}

func TestGenerateOrphanAndOutputInvalid(t *testing.T) {
	root := t.TempDir()
	write(t, root, "templates/fn.md", "{{node.props.Title}}\n")
	write(t, root, "docs/billing-plans/billing.gone.md", "old\n")
	cfg := docConfig()
	cfg.Codegen.Generators[0].Fill = nil
	cfg.Codegen.Generators[0].Where = nil
	doc := docFixture(nil)
	doc.Nodes[2].Props.(map[string]any)["ID"] = "../escape"
	res, err := Run(Input{Root: root, Doc: doc, Cfg: cfg, Write: true})
	if err != nil {
		t.Fatal(err)
	}
	got := codes(res)
	want := []string{CodeOrphan + " docs/billing-plans/billing.gone.md", CodeOutputInvalid + " app/admin.go"}
	sort.Strings(want)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("results = %v, want %v", got, want)
	}
}

// An output path that names a template or the config file is
// output-invalid and never written.
func TestGenerateNeverOverwritesProtectedFiles(t *testing.T) {
	for _, target := range []string{"templates/fn.md", config.FileName} {
		root := t.TempDir()
		write(t, root, "templates/fn.md", "{{node.props.Title}}\n")
		write(t, root, config.FileName, "export default {};\n")
		cfg := docConfig()
		cfg.Codegen.Generators[0].Fill = nil
		cfg.Codegen.Generators[0].Where = nil
		cfg.Codegen.Generators[0].Subject = &config.Subject{One: "Feature"}
		cfg.Codegen.Generators[0].Output = target
		res, err := Run(Input{Root: root, Doc: docFixture(nil), Cfg: cfg, Write: true})
		if err != nil {
			t.Fatal(err)
		}
		if got := codes(res); len(got) != 1 || got[0] != CodeOutputInvalid+" app/feature.go" {
			t.Fatalf("%s: results = %v, want one output-invalid", target, got)
		}
		if got := read(t, root, "templates/fn.md"); got != "{{node.props.Title}}\n" {
			t.Fatalf("%s: template overwritten: %q", target, got)
		}
		if got := read(t, root, config.FileName); got != "export default {};\n" {
			t.Fatalf("%s: config overwritten: %q", target, got)
		}
	}
}

func TestGenerateLiteralTokensAndShapeOverride(t *testing.T) {
	root := t.TempDir()
	write(t, root, "templates/literal.txt", "id=@ID@ title=@TITLE@\n")
	write(t, root, "templates/square.txt", "[[node.props.Title]] {{kept}}\n")
	cfg := docConfig()
	cfg.Codegen.GlobalConfig = nil
	cfg.Codegen.Generators = []config.Generator{
		{
			ID: "literal", Subject: &config.Subject{One: "Functionality"},
			Template: "templates/literal.txt", Output: "out/@ID@.txt",
			Tokens: map[string]config.Token{"@ID@": {Path: "node.props.ID"}, "@TITLE@": {Path: "node.props.Title", Transform: "upper"}},
		},
		{
			ID: "square", Subject: &config.Subject{One: "Feature"},
			TokenShape: &config.TokenShape{Start: "[[", End: "]]"},
			Template:   "templates/square.txt", Output: "out/[[node.props.Title]].txt",
		},
	}
	if _, err := Run(Input{Root: root, Doc: docFixture(nil), Cfg: cfg, Write: true}); err != nil {
		t.Fatal(err)
	}
	if got := read(t, root, "out/billing.list.txt"); got != "id=billing.list title=LIST PLANS\n" {
		t.Errorf("literal tokens = %q", got)
	}
	if got := read(t, root, "out/Billing & Plans.txt"); got != "Billing & Plans {{kept}}\n" {
		t.Errorf("shape override = %q", got)
	}
}

func TestGenerateTemplateErrors(t *testing.T) {
	root := t.TempDir()
	cases := map[string]string{
		"unknown":  "{{nope}}\n",
		"unclosed": "{{#each node.props.Input.fields}}x\n",
		"loopRoot": "{{value.name}}\n",
		"nested":   "{{fill \"a\"}}{{fill \"b\"}}{{/fill}}{{/fill}}\n",
	}
	for name, body := range cases {
		write(t, root, "templates/fn.md", body)
		_, err := Run(Input{Root: root, Doc: docFixture(nil), Cfg: docConfig()})
		if err == nil || !strings.Contains(err.Error(), "fn-docs") {
			t.Errorf("%s: err = %v, want generator-invalid", name, err)
		}
	}
}

// Object entries iterate in key order and bind the source key, with
// the props key escaping undone.
func TestEachObjectSourceKeys(t *testing.T) {
	root := t.TempDir()
	write(t, root, "templates/fn.md", "{{#each node.props.Out}}{{key}}={{value}};{{/each}}\n")
	cfg := docConfig()
	cfg.Codegen.Generators[0].Fill = nil
	cfg.Codegen.Generators[0].Where = nil
	doc := docFixture(nil)
	doc.Nodes[1].Props.(map[string]any)["Out"] = map[string]any{"ok": "bool", "$$type": "nil", "a": "int"}
	if _, err := Run(Input{Root: root, Doc: doc, Cfg: cfg, Write: true}); err != nil {
		t.Fatal(err)
	}
	if got := read(t, root, "docs/billing-plans/billing.list.md"); got != "$type=nil;a=int;ok=bool;\n" {
		t.Errorf("each over object = %q", got)
	}
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{"Billing & Plans": "billing-plans", "  Çağrı Merkezi ": "çağrı-merkezi", "a--b": "a-b", "": ""} {
		if got := slug(in); got != want {
			t.Errorf("slug(%q) = %q, want %q", in, got, want)
		}
	}
}
