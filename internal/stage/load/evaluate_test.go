package load

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/toolerror"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/diagnostics"
)

func toolErrID(err error) string {
	var te *diagnostics.ToolError
	if errors.As(err, &te) {
		return te.ID
	}
	return ""
}

func writeFile(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestEvaluateLiteralsAndConsts(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, config.FileName, `
import type { BackboneConfig } from "hoc-backbone";
const base = { id: "src", path: "src", canNotContain: [] };
const extra = { severity: "warning" };
export default {
  version: 1,
  directories: [{ ...base, ...extra, note: `+"`tpl`"+`, n: -2.5, hex: 0x10 }],
  rules: [],
} satisfies BackboneConfig;
`)
	res, err := evaluateConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	m, ok := res.Value.(map[string]any)
	if !ok {
		t.Fatalf("value type %T", res.Value)
	}
	dirs := m["directories"].([]any)
	d0 := dirs[0].(map[string]any)
	if d0["id"] != "src" || d0["severity"] != "warning" || d0["note"] != "tpl" || d0["n"] != -2.5 || d0["hex"] != float64(16) {
		t.Fatalf("dir = %#v", d0)
	}
	if len(res.Modules) != 1 || res.Modules[0].Source != config.FileName {
		t.Fatalf("modules = %+v", res.Modules)
	}
}

// Identity escapes (\\, \", \S) keep the character after them.
func TestEvaluateStringEscapes(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, config.FileName, `export default { x: { a: "a\\Sb", q: "say \"hi\"", s: 'it\'s', n: "l1\nl2\u0041" } };`)
	res, err := evaluateConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	x := res.Value.(map[string]any)["x"].(map[string]any)
	want := map[string]string{"a": `a\Sb`, "q": `say "hi"`, "s": "it's", "n": "l1\nl2A"}
	for k, v := range want {
		if x[k] != v {
			t.Errorf("%s = %q, want %q", k, x[k], v)
		}
	}
}

func TestEvaluateRelativeImport(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "fragment.mts", `
export default {
  rules: [{ id: "r1", condition: { where: { operand: "node.id", op: "exists" } }, result: { message: "m", severity: "error" } }],
};
`)
	writeFile(t, root, config.FileName, `
import frag from "./fragment.mts";
export default { rules: frag.rules };
`)
	low, err := lower(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(low.Config.Rules) != 1 || low.Config.Rules[0].ID != "r1" {
		t.Fatalf("rules = %+v", low.Config.Rules)
	}
	if low.Config.Rules[0].Source != "fragment.mts#default" {
		t.Fatalf("r1 source = %q", low.Config.Rules[0].Source)
	}
}

func TestEvaluateNotStatic(t *testing.T) {
	cases := map[string]string{
		"call":         "export default { rules: require('x') };\n",
		"let":          "let x = 1;\nexport default {};\n",
		"conditional":  "export default { rules: true ? [] : [] };\n",
		"binary":       "export default { version: 1 + 1 };\n",
		"templateSub":  "export default { x: `${1}` };\n",
		"namespace":    "import * as ns from \"./x.mts\";\nexport default {};\n",
		"method":       "export default { x: { m { return 1; } } };\n",
		"bigint":       "export default { v: 10n };\n",
		"regex":        "export default { v: /x/ };\n",
		"hole":         "export default { v: [1, , 3] };\n",
		"getter":       "export default { get m() { return 1; } };\n",
		"computedKey":  "export default { [\"k\"]: 1 };\n",
		"optional":     "const x = {};\nexport default { v: x?.y };\n",
		"minusIdent":   "const x = 1;\nexport default { v: -x };\n",
		"unbound":      "export default { v: nope };\n",
		"undefined":    "export default { v: undefined };\n",
		"arrow":        "export default { v: () => 1 };\n",
		"spreadScalar": "export default { v: [...1] };\n",
		"spreadObjArr": "export default { v: { ...[] } };\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, root, "x.mts", "export default {};\n")
			writeFile(t, root, config.FileName, body)
			_, err := evaluateConfig(root)
			if err == nil {
				t.Fatalf("expected error for %s", name)
			}
			first := err
			if me, ok := err.(*multiEvalError); ok && len(me.errs) > 0 {
				first = me.errs[0]
			}
			ee, ok := first.(*evalError)
			if !ok || ee.id != "backbone/config/not-static" {
				t.Fatalf("err = %#v, want backbone/config/not-static", err)
			}
		})
	}
}

func TestEvaluateImportNotFoundAndCycle(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, config.FileName, "import x from \"./missing.mts\";\nexport default {};\n")
	if _, err := evaluateConfig(root); err == nil {
		t.Fatal("expected import-not-found")
	} else if ee, _ := err.(*evalError); ee == nil || ee.id != "backbone/config/import-not-found" {
		t.Fatalf("err = %#v", err)
	}

	root2 := t.TempDir()
	writeFile(t, root2, "a.mts", "import b from \"./b.mts\";\nexport default {};\n")
	writeFile(t, root2, "b.mts", "import a from \"./a.mts\";\nexport default {};\n")
	writeFile(t, root2, config.FileName, "import a from \"./a.mts\";\nexport default {};\n")
	if _, err := evaluateConfig(root2); err == nil {
		t.Fatal("expected import-cycle")
	} else if ee, _ := err.(*evalError); ee == nil || ee.id != "backbone/config/import-cycle" {
		t.Fatalf("err = %#v", err)
	}
}

func TestLowerEmptyAndUnknownKey(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, config.FileName, "export default { version: 1, rules: [] };\n")
	low, err := lower(root)
	if err != nil {
		t.Fatal(err)
	}
	if !emptyResult(low) {
		t.Fatalf("expected empty lowered config, got %+v", low.Config)
	}

	for _, src := range []string{
		"export default { bogus: 1 };\n",
		"export default { hooks: [] };\n",
		"export default { limits: { tagBytesPerHook: 1 } };\n",
	} {
		writeFile(t, root, config.FileName, src)
		if _, err := lower(root); err == nil || toolErrID(err) != "backbone/config/unknown-key" {
			t.Fatalf("%s: err = %v, want backbone/config/unknown-key", src, err)
		}
	}
	writeFile(t, root, config.FileName, "export default { limits: { adapterTimeout: 30 } };\n")
	if _, err := lower(root); err != nil {
		t.Fatalf("limits.adapterTimeout: %v", err)
	}

	// Root "name" is backbone/config/invalid, not unknown-key.
	writeFile(t, root, config.FileName, "export default { name: \"x\" };\n")
	if _, err := lower(root); err == nil || toolErrID(err) != "backbone/config/invalid" {
		t.Fatalf("err = %v, want backbone/config/invalid", err)
	}
}

func TestLowerNodeTypesTree(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, config.FileName, `
export default {
  nodeTypes: {
    go: { api: { Feature: { type: "Feature" } }, Db: { type: "go.example.com/db.Pool" } },
    PublicFunction: { type: "languagePrimitives.go.function.exported" },
  },
  rules: [
    { id: "r1", subject: { type: "Feature" }, on: "node", condition: { where: { operand: "node.id", op: "exists" } }, result: { message: "m", severity: "error" } },
    { id: "r2", subject: { api: { Feature: { type: "Feature" } } }, on: "node", condition: { where: { operand: "node.id", op: "exists" } }, result: { message: "m", severity: "error" } },
  ],
  directories: [{ id: "core", path: "internal", canNotContain: [{ type: "languagePrimitives.go.function.exported" }] }],
};
`)
	low, err := lower(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := low.Config.NodeTypes["Feature"].Type; got != "Feature" {
		t.Fatalf("Feature type = %q", got)
	}
	if got := low.Config.NodeTypes["Db"].Type; got != "go.example.com/db.Pool" {
		t.Fatalf("Db type = %q", got)
	}
	if got := low.Config.NodeTypes["PublicFunction"].Type; got != "languagePrimitives.go.function.exported" {
		t.Fatalf("PublicFunction type = %q", got)
	}
	r1 := low.Config.Rules[0]
	if r1.Subject == nil || r1.Subject.One != "Feature" {
		t.Fatalf("r1 subject = %+v, want Feature", r1.Subject)
	}
	r2 := low.Config.Rules[1]
	if r2.Subject == nil || r2.Subject.One != "Feature" {
		t.Fatalf("r2 subject = %+v, want Feature", r2.Subject)
	}
	dir := low.Config.Directories[0]
	if len(dir.CanNotContain) != 1 || dir.CanNotContain[0] != "languagePrimitives.go.function.exported" {
		t.Fatalf("canNotContain = %v", dir.CanNotContain)
	}

	invalidTrees := map[string]string{
		"dup leaf name":  `export default { nodeTypes: { a: { Feature: { type: "Feature" } }, b: { Feature: { type: "Other" } } } };`,
		"dup type value": `export default { nodeTypes: { Feature: { type: "Feature" }, Other: { type: "Feature" } } };`,
		"leaf extra key": `export default { nodeTypes: { Feature: { type: "Feature", select: ["x"] } } };`,
		"empty group":    `export default { nodeTypes: { go: {} } };`,
		"bad leaf name":  `export default { nodeTypes: { feature: { type: "Feature" } } };`,
	}
	for name, body := range invalidTrees {
		t.Run(name, func(t *testing.T) {
			writeFile(t, root, config.FileName, body+"\n")
			if _, err := lower(root); err == nil || toolErrID(err) != "backbone/config/invalid" {
				t.Fatalf("err = %v, want backbone/config/invalid", err)
			}
		})
	}
}

func TestLowerDuplicateID(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, config.FileName, `
export default { rules: [
  { id: "x", condition: { where: { operand: "repo", op: "exists" } }, result: { message: "m", severity: "error" } },
  { id: "x", condition: { where: { operand: "repo", op: "exists" } }, result: { message: "m", severity: "error" } },
] };
`)
	if _, err := lower(root); err == nil || toolErrID(err) != "backbone/config/duplicate-id" {
		t.Fatalf("err = %v, want backbone/config/duplicate-id", err)
	}
}

// A stale ignore-entry rule reference warns with the target
// key ignore[<i>].rules; tool-error ids are stale (they never
// become results), while diagnostic and broken-code ids are known.
func TestIgnoreStaleReferenceKey(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, config.FileName, `
export default {
  rules: [
    { id: "r1", condition: { where: { operand: "repo", op: "exists" } }, result: { message: "m", severity: "error" } },
  ],
  ignore: [
    { id: "known-rule", file: "src/a.go", rules: ["r1"], reason: "x" },
    { id: "tool-id", file: "src/a.go", rules: ["backbone/tool/usage"], reason: "x" },
    { id: "ts-code", file: "src/a.go", rules: ["backbone/ts/ts2307"], reason: "x" },
    { id: "gone", file: "src/a.go", rules: ["renamed-rule"], reason: "x" },
  ],
};
`)
	low, err := lower(root)
	if err != nil {
		t.Fatal(err)
	}
	var stale []config.Warning
	for _, w := range low.Warnings {
		if w.ID == "backbone/config/stale-reference" {
			stale = append(stale, w)
		}
	}
	if len(stale) != 2 {
		t.Fatalf("stale warnings = %v, want 2 (tool-id, gone)", stale)
	}
	if stale[0].Key != "ignore[1].rules" || stale[1].Key != "ignore[3].rules" {
		t.Fatalf("stale keys = %q, %q, want ignore[1].rules, ignore[3].rules", stale[0].Key, stale[1].Key)
	}
}

func TestLoadLoweredEmpty(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, config.FileName, "export default { version: 1 };\n")
	res, terr := Load(root, nil)
	if terr != nil {
		t.Fatal(toolerror.Format(terr))
	}
	if !res.Empty || res.Lowered == nil {
		t.Fatalf("res = %+v", res)
	}
}

func TestEvaluateExpressions(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, config.FileName, `
const base = { id: "src", path: "src" };
const extra = { severity: "warning" };
const frag = { rules: [{ id: "r1" }] };
const arr = ["a", "b"];
export default {
  version: 1,
  rules: frag.rules,
  first: arr[0],
  byKey: frag["rules"],
  neg: -2.5,
  hex: 0x10,
  paren: (7),
  asv: "x" as string,
  sat: true satisfies boolean,
  nn: base!,
  tpl: `+"`plain`"+`,
  spread: [...arr, 3],
  merged: { ...base, ...extra },
  short: { base },
};
`)
	res, err := evaluateConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	m, ok := res.Value.(map[string]any)
	if !ok {
		t.Fatalf("value type %T", res.Value)
	}
	if m["version"] != float64(1) || m["neg"] != -2.5 || m["hex"] != float64(16) || m["paren"] != float64(7) {
		t.Fatalf("numbers: %#v", m)
	}
	rules := m["rules"].([]any)
	if rules[0].(map[string]any)["id"] != "r1" {
		t.Fatalf("rules = %#v", rules)
	}
	if m["first"] != "a" || m["byKey"] == nil || m["asv"] != "x" || m["sat"] != true || m["tpl"] != "plain" {
		t.Fatalf("misc: %#v", m)
	}
	merged := m["merged"].(map[string]any)
	if merged["id"] != "src" || merged["severity"] != "warning" {
		t.Fatalf("merged = %#v", merged)
	}
	short := m["short"].(map[string]any)
	if short["base"].(map[string]any)["path"] != "src" {
		t.Fatalf("short = %#v", short)
	}
	spread := m["spread"].([]any)
	if len(spread) != 3 || spread[2] != float64(3) {
		t.Fatalf("spread = %#v", spread)
	}
	if m["nn"].(map[string]any)["id"] != "src" {
		t.Fatalf("nn = %#v", m["nn"])
	}
}

func TestEvaluateImportTypeOnlyIdentity(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "fragment.mts", `
export default {
  rules: [{ id: "r1" }],
};
`)
	writeFile(t, root, config.FileName, `
import frag, { type Rule } from "./fragment.mts";
export default { rules: frag.rules };
`)
	res, err := evaluateConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	m, ok := res.Value.(map[string]any)
	if !ok {
		t.Fatalf("value type %T", res.Value)
	}
	rules := m["rules"].([]any)
	if len(rules) != 1 || rules[0].(map[string]any)["id"] != "r1" {
		t.Fatalf("rules = %#v", rules)
	}
	// Identity attribution: the fragment default object is registered.
	found := false
	for _, srcID := range res.Identity {
		if srcID == "fragment.mts#default" {
			found = true
		}
	}
	if !found {
		t.Fatalf("identity = %v, want fragment.mts#default", res.Identity)
	}
}

// Exports wildcard keys and array fallbacks resolve.
func TestExportsWildcardAndArray(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "node_modules/pkg/package.json", `{
  "name": "pkg", "version": "1.0.0",
  "exports": {
    "./features/*": ["./missing/*", "./dist/features/*"],
    ".": "./index.mjs"
  }
}
`)
	writeFile(t, root, "node_modules/pkg/dist/features/alpha.mjs", "export const alpha = { id: \"r1\" };\n")
	writeFile(t, root, "node_modules/pkg/index.mjs", "export const main = { id: \"r0\" };\n")
	writeFile(t, root, config.FileName, `
import { alpha } from "pkg/features/alpha";
export default { rules: [alpha] };
`)
	res, err := evaluateConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	m, ok := res.Value.(map[string]any)
	if !ok {
		t.Fatalf("value type %T", res.Value)
	}
	rules := m["rules"].([]any)
	if len(rules) != 1 || rules[0].(map[string]any)["id"] != "r1" {
		t.Fatalf("rules = %#v", rules)
	}
}

// An extensionless exact file never resolves (the resolved
// file must carry .mts/.ts/.mjs/.js).
func TestExtensionlessExactFileRejected(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "noext", "export default {};\n")
	writeFile(t, root, config.FileName, "import x from \"./noext\";\nexport default { rules: [x] };\n")
	if _, err := evaluateConfig(root); err == nil {
		t.Fatal("extensionless exact file must not resolve")
	}
}

// Two installs of the same version are one module when the
// bytes agree, and a hard error when they differ.
func TestSameVersionInstallsDedupeAndConflict(t *testing.T) {
	setup := func(t *testing.T, secondBody string) string {
		root := t.TempDir()
		pkg := `{"name":"dup","version":"2.0.0","main":"index.mjs"}`
		writeFile(t, root, "a/node_modules/dup/package.json", pkg)
		writeFile(t, root, "a/node_modules/dup/index.mjs", "export const v = { id: \"r1\" };\n")
		writeFile(t, root, "b/node_modules/dup/package.json", pkg)
		writeFile(t, root, "b/node_modules/dup/index.mjs", secondBody)
		writeFile(t, root, "a/use.mts", "import { v } from \"dup\";\nexport { v };\n")
		writeFile(t, root, "b/use.mts", "import { v } from \"dup\";\nexport { v };\n")
		writeFile(t, root, config.FileName, `
import { v as va } from "./a/use.mts";
import { v as vb } from "./b/use.mts";
export default { rules: [va, vb] };
`)
		return root
	}
	root := setup(t, "export const v = { id: \"r1\" };\n")
	res, err := evaluateConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	dupCount := 0
	for _, mod := range res.Modules {
		if mod.Source == "npm:dup@2.0.0/index.mjs" {
			dupCount++
		}
	}
	if dupCount != 1 {
		t.Fatalf("identical installs must dedupe to one module, got %d in %v", dupCount, res.Modules)
	}

	root = setup(t, "export const v = { id: \"DIFFERENT\" };\n")
	if _, err := evaluateConfig(root); err == nil || !strings.Contains(err.Error(), "backbone/config/invalid") {
		t.Fatalf("differing installs err = %v, want backbone/config/invalid", err)
	}
}

// nodeTypes:{} is a group with no leaves — invalid.
// Exactly one containment mode; ignore MUST be true.
func TestDirectoryModeInvalid(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"both modes", `directories: [{ id: "a", path: "src", canContain: [], canNotContain: [] }]`},
		{"no mode", `directories: [{ id: "a", path: "src" }]`},
		{"ignore false", `directories: [{ id: "a", path: "src", ignore: false }]`},
		{"ignore plus canContain", `directories: [{ id: "a", path: "src", ignore: true, canContain: [] }]`},
	}
	for _, tc := range cases {
		root := t.TempDir()
		writeFile(t, root, config.FileName, "export default { "+tc.body+" };\n")
		if _, err := lower(root); err == nil || toolErrID(err) != "backbone/config/directories-mode-invalid" {
			t.Errorf("%s: err = %v, want directories-mode-invalid", tc.name, err)
		}
	}
	// Each single mode lowers cleanly.
	for _, body := range []string{
		`directories: [{ id: "a", path: "src", ignore: true }]`,
		`directories: [{ id: "a", path: "src", canContain: [] }]`,
		`directories: [{ id: "a", path: "src", canNotContain: [] }]`,
	} {
		root := t.TempDir()
		writeFile(t, root, config.FileName, "export default { "+body+" };\n")
		if _, err := lower(root); err != nil {
			t.Errorf("single mode %s: unexpected err %v", body, err)
		}
	}
}

// Identical normalised masks duplicate (including
// *.types.* vs **/*.types.*); case-only differences conflict.
func TestDirectoryMaskDuplicateAndCaseConflict(t *testing.T) {
	dup := `
export default { directories: [
  { id: "a", path: "*.types.*", canContain: [] },
  { id: "b", path: "**/*.types.*", canContain: [] },
]};
`
	root := t.TempDir()
	writeFile(t, root, config.FileName, dup)
	if _, err := lower(root); err == nil || toolErrID(err) != "backbone/config/directories-duplicate" {
		t.Fatalf("dup err = %v, want directories-duplicate", err)
	}
	conflict := `
export default { directories: [
  { id: "a", path: "Src/App", canContain: [] },
  { id: "b", path: "src/app", canContain: [] },
]};
`
	root = t.TempDir()
	writeFile(t, root, config.FileName, conflict)
	if _, err := lower(root); err == nil || toolErrID(err) != "backbone/config/directories-case-conflict" {
		t.Fatalf("conflict err = %v, want directories-case-conflict", err)
	}
}

// Ignore edgeTo with an unknown node type is
// selector-unknown-type at lowering.
func TestIgnoreEdgeToUnknownType(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, config.FileName, `
export default {
  nodeTypes: { Fn: { type: "Fn" } },
  directories: [{ id: "src", path: "src", canNotContain: [] }],
  ignore: [{
    id: "x1", file: "src/**", rules: ["src"], reason: "test",
    edgeTo: "Nope",
  }],
};
`)
	if _, err := lower(root); err == nil || toolErrID(err) != "backbone/config/selector-unknown-type" {
		t.Fatalf("err = %v, want selector-unknown-type", err)
	}
}

func TestEmptyNodeTypesInvalid(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, config.FileName, "export default { nodeTypes: {} };\n")
	if _, err := lower(root); err == nil || toolErrID(err) != "backbone/config/invalid" {
		t.Fatalf("err = %v, want backbone/config/invalid", err)
	}
}

// Subtree expansion follows declaration (tree) order, an
// unknown type value is an error, and a single-object canContain
// expands.
func TestExpansionOrderUnknownAndSingleObject(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, config.FileName, `
export default {
  nodeTypes: {
    go: {
      Zebra: { type: "go.example.com/Zebra" },
      Alpha: { type: "go.example.com/Alpha" },
    },
  },
  directories: [{
    id: "src", path: "src",
    canContain: { go: { Zebra: { type: "go.example.com/Zebra" }, Alpha: { type: "go.example.com/Alpha" } } },
  }],
  rules: [{
    id: "r1",
    subject: { go: { Zebra: { type: "go.example.com/Zebra" }, Alpha: { type: "go.example.com/Alpha" } } },
    on: "node",
    condition: { where: { operand: "node.id", op: "exists" } },
    result: { message: "m", severity: "error" },
  }],
};
`)
	low, err := lower(root)
	if err != nil {
		t.Fatal(err)
	}
	subj := low.Config.Rules[0].Subject
	if len(subj.Many) != 2 || subj.Many[0] != "Zebra" || subj.Many[1] != "Alpha" {
		t.Fatalf("subject expansion order = %#v, want Zebra,Alpha (declaration order)", subj.Many)
	}
	cc := low.Config.Directories[0].CanContain
	if len(cc) != 2 || cc[0] != "Zebra" || cc[1] != "Alpha" {
		t.Fatalf("single-object canContain = %v, want [Zebra Alpha]", cc)
	}

	writeFile(t, root, config.FileName, `
export default {
  nodeTypes: { Feature: { type: "go.example.com/Feature" } },
  rules: [{
    id: "r1", subject: { type: "go.example.com/Nope" }, on: "node",
    condition: { where: { operand: "node.id", op: "exists" } },
    result: { message: "m", severity: "error" },
  }],
};
`)
	if _, err := lower(root); err == nil || toolErrID(err) != "backbone/config/selector-unknown-type" {
		t.Fatalf("unknown type err = %v, want backbone/config/selector-unknown-type", err)
	}
}

// Ignore id shape, reserved first segments,
// meta-entry unknown-reference, and failures enumerations.
func TestIDValidationBatch(t *testing.T) {
	root := t.TempDir()
	cases := []struct{ body, wantID string }{
		{"export default { ignore: [{ id: \"Bad Id\" }] };\n", "backbone/config/invalid"},
		{"export default { rules: [{ id: \"backbone\" }] };\n", "backbone/config/invalid"},
		{"export default { ignore: [{ id: \"m1\", target: { kind: \"ignoreEntry\", key: \"ghost\" } }] };\n", "backbone/config/unknown-reference"},
		{"export default { failures: { brokenCode: \"fatal\" } };\n", "backbone/config/invalid"},
		{"export default { failures: { kernelFault: \"off\" } };\n", "backbone/config/invalid"},
	}
	for _, tc := range cases {
		writeFile(t, root, config.FileName, tc.body)
		if _, err := lower(root); err == nil || toolErrID(err) != tc.wantID {
			t.Fatalf("%s: err = %v, want %s", tc.body, err, tc.wantID)
		}
	}
}

// A locally re-exported import keeps the origin module's
// source identity (the literal's module owns it).
func TestReExportKeepsOriginIdentity(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "lib.mts", "export const types = { Feature: { type: \"go.example.com/Feature\" } };\n")
	writeFile(t, root, config.FileName, `
import { types } from "./lib.mts";
export { types };
export default { nodeTypes: types };
`)
	low, err := lower(root)
	if err != nil {
		t.Fatal(err)
	}
	nt, ok := low.Config.NodeTypes["Feature"]
	if !ok {
		t.Fatalf("nodeTypes = %v", low.Config.NodeTypes)
	}
	if nt.Source != "lib.mts#types" {
		t.Fatalf("leaf source = %q, want lib.mts#types", nt.Source)
	}
}
