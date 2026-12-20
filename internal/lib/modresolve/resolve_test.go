package modresolve

import (
	"os"
	"path/filepath"
	"testing"
)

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

// The backbone package resolving (exports entry in an
// ancestor node_modules) is found; a bare directory without a
// resolvable entry is not.
func TestResolveBackbonePackage(t *testing.T) {
	root := t.TempDir()
	// Nearest package.json wins: an unresolvable entry means no
	// resolution even though ancestors may carry a backbone package.
	writeFile(t, root, "node_modules/hoc-backbone/package.json", `{"name":"hoc-backbone","version":"0.0.1","exports":{".":"./missing.mjs"}}`)
	if _, ok := Resolve("hoc-backbone", root); ok {
		t.Fatal("unresolvable exports entry must not count as resolved")
	}
	writeFile(t, root, "node_modules/hoc-backbone/package.json", `{"name":"hoc-backbone","version":"0.0.1","exports":{".":"./index.mjs"}}`)
	writeFile(t, root, "node_modules/hoc-backbone/index.mjs", "export const x = 1;\n")
	sub := filepath.Join(root, "sub", "deep")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, ok := Resolve("hoc-backbone", sub); !ok {
		t.Fatal("backbone resolving via ancestor node_modules must be detected")
	}
}
