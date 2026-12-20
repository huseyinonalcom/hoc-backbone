package scan

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/diagnostics"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/scanset"
)

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func compute(t *testing.T, root string, dirs []config.DirectoryEntry) *scanset.Result {
	t.Helper()
	res, err := Compute(root, &config.Config{Directories: dirs}, nil, nil)
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	return res
}

func fileSet(res *scanset.Result) map[string]scanset.ScannedFile {
	out := map[string]scanset.ScannedFile{}
	for _, f := range res.Files {
		out[f.Path] = f
	}
	return out
}

func walkedSetOf(res *scanset.Result) map[string]bool {
	out := map[string]bool{}
	for _, p := range res.Walked {
		out[p] = true
	}
	return out
}

func entry(id, path string) config.DirectoryEntry {
	return config.DirectoryEntry{ID: id, Path: path, CanNotContain: []string{}}
}

// Rule 1: only files matched by a non-ignore entry are in the
// scan set; other walked files stay walked-tier only.
func TestScanSetMembership(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "src/a.ts", "export const a = 1;\n")
	writeFile(t, root, "src/b.md", "# hi\n")
	writeFile(t, root, "src/c.go", "package x\n")
	writeFile(t, root, "other/d.ts", "export const d = 1;\n")

	res := compute(t, root, []config.DirectoryEntry{entry("app", "src/**/*.ts")})
	files := fileSet(res)
	if _, ok := files["src/a.ts"]; !ok {
		t.Errorf("src/a.ts missing from scan set; got %v", res.Files)
	}
	for _, p := range []string{"src/b.md", "src/c.go", "other/d.ts"} {
		if _, ok := files[p]; ok {
			t.Errorf("%s must not be in the scan set", p)
		}
	}
	walked := walkedSetOf(res)
	for _, p := range []string{"src/b.md", "src/c.go"} {
		if !walked[p] {
			t.Errorf("%s must be walked tier", p)
		}
	}
	if walked["other/d.ts"] {
		t.Errorf("other/d.ts is outside every walk root; must not be walked")
	}
}

// An ignore governing entry removes the file,
// a more specific non-ignore entry inside it brings files back.
func TestIgnoreGoverningAndReinclude(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "src/a.ts", "export const a = 1;\n")
	writeFile(t, root, "src/ignored/x.ts", "export const x = 1;\n")
	writeFile(t, root, "src/ignored/keep/y.ts", "export const y = 1;\n")

	res := compute(t, root, []config.DirectoryEntry{
		entry("app", "src/**"),
		{ID: "ign", Path: "src/ignored", Ignore: true},
		entry("keep", "src/ignored/keep"),
	})
	files := fileSet(res)
	if _, ok := files["src/a.ts"]; !ok {
		t.Errorf("src/a.ts missing: %v", res.Files)
	}
	if _, ok := files["src/ignored/x.ts"]; ok {
		t.Errorf("src/ignored/x.ts governed by ignore entry; must be out")
	}
	if _, ok := files["src/ignored/keep/y.ts"]; !ok {
		t.Errorf("src/ignored/keep/y.ts must be re-included by the more specific entry")
	}
	if !walkedSetOf(res)["src/ignored/x.ts"] {
		t.Errorf("rule-2 removed files stay walked tier")
	}
}

// Ignore entries never start a walk.
func TestIgnoreEntryNeverWalks(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "gen/g.ts", "export const g = 1;\n")
	writeFile(t, root, "src/a.ts", "export const a = 1;\n")

	res := compute(t, root, []config.DirectoryEntry{
		entry("app", "src/**"),
		{ID: "ign", Path: "gen/**", Ignore: true},
	})
	if walkedSetOf(res)["gen/g.ts"] {
		t.Errorf("gen/g.ts visited by an ignore entry's walk")
	}
}

// "*.types.*" normalises to "**/*.types.*" and matches at
// any depth, including the repo root.
func TestMaskNormalization(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "x.types.ts", "export type X = 1;\n")
	writeFile(t, root, "deep/nested/y.types.ts", "export type Y = 1;\n")
	writeFile(t, root, "deep/z.ts", "export const z = 1;\n")

	res := compute(t, root, []config.DirectoryEntry{entry("types", "*.types.*")})
	files := fileSet(res)
	for _, p := range []string{"x.types.ts", "deep/nested/y.types.ts"} {
		if _, ok := files[p]; !ok {
			t.Errorf("%s must match *.types.* at any depth; got %v", p, res.Files)
		}
	}
	if _, ok := files["deep/z.ts"]; ok {
		t.Errorf("deep/z.ts must not match *.types.*")
	}
}

// The repo-root .gitignore loads for a single-segment literal
// walk root, and intermediate .gitignore files load for nested roots.
func TestGitignorePreloadLiteralRoots(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, ".gitignore", "*.log\n")
	writeFile(t, root, "src/a.ts", "export const a = 1;\n")
	writeFile(t, root, "src/x.log", "nope\n")
	writeFile(t, root, "a/.gitignore", "*.tmp\n")
	writeFile(t, root, "a/b/c.ts", "export const c = 1;\n")
	writeFile(t, root, "a/b/y.tmp", "nope\n")
	writeFile(t, root, "a/b/z.log", "nope\n")

	res := compute(t, root, []config.DirectoryEntry{
		entry("app", "src/**"),
		entry("nested", "a/b/**"),
	})
	files := fileSet(res)
	for _, p := range []string{"src/x.log", "a/b/y.tmp", "a/b/z.log"} {
		if _, ok := files[p]; ok {
			t.Errorf("%s excluded by an ancestor .gitignore; must be out", p)
		}
		if walkedSetOf(res)[p] {
			t.Errorf("%s must not be walked", p)
		}
	}
	for _, p := range []string{"src/a.ts", "a/b/c.ts"} {
		if _, ok := files[p]; !ok {
			t.Errorf("%s must be scanned; got %v", p, res.Files)
		}
	}
	if !walkedSetOf(res)[".gitignore"] {
		t.Errorf("the root .gitignore itself is walked tier")
	}
}

// opt-in: with `gen/` or `gen/**` in the root .gitignore, a
// literal entry for `gen` scans gen/api.ts, while `*.log` still
// excludes gen/x.log.
func TestGitignoreOptInDisregard(t *testing.T) {
	for _, pat := range []string{"gen/", "gen/**"} {
		root := t.TempDir()
		writeFile(t, root, ".gitignore", pat+"\n*.log\n")
		writeFile(t, root, "gen/api.ts", "export const a = 1;\n")
		writeFile(t, root, "gen/x.log", "nope\n")

		res := compute(t, root, []config.DirectoryEntry{entry("gen", "gen")})
		files := fileSet(res)
		if _, ok := files["gen/api.ts"]; !ok {
			t.Errorf("pattern %q: gen/api.ts must be opted in; got %v", pat, res.Files)
		}
		if _, ok := files["gen/x.log"]; ok {
			t.Errorf("pattern %q: *.log must still exclude gen/x.log", pat)
		}
	}
}

// Walked tier: entered directories appear in Walked.
func TestWalkedIncludesDirectories(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "src/sub/a.ts", "export const a = 1;\n")

	res := compute(t, root, []config.DirectoryEntry{entry("app", "src/**")})
	walked := walkedSetOf(res)
	if !walked["src/sub"] {
		t.Errorf("entered directory src/sub must be walked tier; got %v", res.Walked)
	}
	if !walked["src/sub/a.ts"] {
		t.Errorf("src/sub/a.ts must be walked tier")
	}
}

// A walk root at or below .backbone is directories-invalid.
func TestBackboneWalkRootInvalid(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, ".backbone/x.ts", "export const x = 1;\n")

	_, err := Compute(root, &config.Config{Directories: []config.DirectoryEntry{
		entry("bad", ".backbone/**"),
	}}, nil, nil)
	if err == nil {
		t.Fatal("expected an error for a .backbone walk root")
	}
	if terr, ok := err.(*diagnostics.ToolError); !ok || terr.ID != "backbone/config/directories-invalid" {
		t.Fatalf("wrong error: %v", err)
	}
}

// A symlinked walk root walks nothing and is reported.
func TestSymlinkWalkRoot(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "real/f.ts", "export const f = 1;\n")
	if err := os.Symlink(filepath.Join(root, "real"), filepath.Join(root, "link")); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}

	res := compute(t, root, []config.DirectoryEntry{entry("lnk", "link/**")})
	if len(res.Files) != 0 {
		t.Errorf("symlinked root must walk nothing; got %v", res.Files)
	}
	found := false
	for _, id := range res.SymlinkEntries {
		if id == "lnk" {
			found = true
		}
	}
	if !found {
		t.Errorf("entry lnk must be reported in SymlinkEntries; got %v", res.SymlinkEntries)
	}
}

// vendor/ next to go.mod is skipped under broad masks and
// opted in by a literal entry naming the package.
func TestVendorExclusionAndOptIn(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "go.mod", "module example.com/x\n")
	writeFile(t, root, "vendor/github.com/acme/lib/lib.go", "package lib\n")
	writeFile(t, root, "main.go", "package main\n")

	res := compute(t, root, []config.DirectoryEntry{entry("all", "**")})
	files := fileSet(res)
	if _, ok := files["vendor/github.com/acme/lib/lib.go"]; ok {
		t.Errorf("vendor file must be skipped under a broad mask")
	}
	if !walkedSetOf(res)["go.mod"] {
		t.Errorf("the go.mod probe is walked tier")
	}

	res = compute(t, root, []config.DirectoryEntry{
		entry("lib", "vendor/github.com/acme/lib"),
	})
	if _, ok := fileSet(res)["vendor/github.com/acme/lib/lib.go"]; !ok {
		t.Errorf("literal vendor entry must opt the package in; got %v", res.Files)
	}
}

// Routing groups: declared languages win (union over matching
// entries); otherwise the extension language is the single group.
func TestScanNormalizesPathsToNFC(t *testing.T) {
	root := t.TempDir()
	// NFD filename (e + combining acute) normalizes to NFC in IR paths.
	writeFile(t, root, "src/cafe\u0301.ts", "export {}\n")
	dir := entry("root", "src")
	dir.Languages = []string{"ts"}
	res := compute(t, root, []config.DirectoryEntry{dir})
	found := false
	for _, f := range res.Files {
		if f.Path == "src/caf\u00e9.ts" {
			found = true
		}
		for _, r := range f.Path {
			if r == '\u0301' {
				t.Errorf("non-NFC path emitted: %q", f.Path)
			}
		}
	}
	if !found {
		t.Errorf("NFC path not found in %v", res.Files)
	}
}

func TestRoutingLanguages(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "src/a.ts", "export const a = 1;\n")
	writeFile(t, root, "src/b.md", "# hi\n")
	writeFile(t, root, "lib/c.go", "package c\n")

	declared := entry("app", "src/**")
	declared.Languages = []string{"ts"}
	res := compute(t, root, []config.DirectoryEntry{
		declared,
		entry("lib", "lib/**"),
	})
	files := fileSet(res)
	a := files["src/a.ts"]
	if len(a.Languages) != 1 || a.Languages[0] != "ts" {
		t.Errorf("src/a.ts languages = %v, want [ts]", a.Languages)
	}
	c := files["lib/c.go"]
	if len(c.Languages) != 1 || c.Languages[0] != "go" {
		t.Errorf("lib/c.go languages = %v, want [go] (extension fallback)", c.Languages)
	}
	// src/b.md matches src/**, so it is scanned and routed to ts
	// by declaration even though its extension language is "other";
	// the ts adapter will ignore it.
	b, ok := files["src/b.md"]
	if !ok {
		t.Fatalf("src/b.md must be scanned under src/**; got %v", res.Files)
	}
	if b.Language != "other" || len(b.Languages) != 1 || b.Languages[0] != "ts" {
		t.Errorf("src/b.md = {Language:%q Languages:%v}, want other/[ts]", b.Language, b.Languages)
	}
}
