package gitwalk

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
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

func walk(t *testing.T, root, base string) []string {
	t.Helper()
	var got []string
	if err := Walk(root, base, map[string]bool{"node_modules": true}, func(rel string) error {
		got = append(got, rel)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	sort.Strings(got)
	return got
}

func TestWalkHonoursGitignore(t *testing.T) {
	root := t.TempDir()
	write(t, root, ".gitignore", "build/\n*.tmp\n")
	write(t, root, "docs/a.md", "")
	write(t, root, "docs/a.tmp", "")
	write(t, root, "docs/build/b.md", "")
	write(t, root, "docs/sub/.gitignore", "c.md\n!keep.tmp\n")
	write(t, root, "docs/sub/c.md", "")
	write(t, root, "docs/sub/d.md", "")
	write(t, root, "docs/sub/keep.tmp", "")
	write(t, root, "docs/node_modules/e.md", "")
	write(t, root, "other/f.md", "")

	want := []string{"docs/a.md", "docs/sub/.gitignore", "docs/sub/d.md", "docs/sub/keep.tmp"}
	if got := walk(t, root, "docs"); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := walk(t, root, "docs/sub"); !reflect.DeepEqual(got, want[1:]) {
		t.Fatalf("base below root: got %v, want %v", got, want[1:])
	}
}

func TestWalkIgnoredBase(t *testing.T) {
	root := t.TempDir()
	write(t, root, ".gitignore", "out/\n")
	write(t, root, "out/gen/a.md", "")
	if got := walk(t, root, "out/gen"); len(got) != 0 {
		t.Fatalf("ignored base: got %v", got)
	}
	if got := walk(t, root, "missing"); len(got) != 0 {
		t.Fatalf("missing base: got %v", got)
	}
}
