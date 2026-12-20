package harvest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func strptr(s string) *string { return &s }

func baseInputs() harvestKeyInputs {
	return harvestKeyInputs{
		ReadSet: []cacheRead{
			{Path: "src/a.go", SHA256: strptr("sha256:aaa")},
			{Path: "src/", SHA256: strptr("sha256:dir")},
			{Path: "go.mod", SHA256: strptr("sha256:mod")},
		},
		ScanSet:          []string{"src/b.go", "src/a.go"},
		LoweredConfig:    []byte(`{"directories":[]}`),
		Env:              []string{"PATH=/bin", "CI=true"},
		RepoRoot:         "/repo",
		KernelVersion:    "0.1.0",
		AdapterVersion:   "0.1.0",
		ToolchainVersion: "go1.25",
	}
}

func TestUnitKeyDeterministic(t *testing.T) {
	k1, err := unitKey(baseInputs())
	if err != nil {
		t.Fatal(err)
	}
	in2 := baseInputs()
	// Order must not matter.
	in2.ReadSet[0], in2.ReadSet[2] = in2.ReadSet[2], in2.ReadSet[0]
	in2.ScanSet[0], in2.ScanSet[1] = in2.ScanSet[1], in2.ScanSet[0]
	in2.Env[0], in2.Env[1] = in2.Env[1], in2.Env[0]
	k2, err := unitKey(in2)
	if err != nil {
		t.Fatal(err)
	}
	if k1 != k2 {
		t.Fatalf("keys differ: %s vs %s", k1, k2)
	}
	if len(k1) != 64 {
		t.Fatalf("key length %d", len(k1))
	}
}

func TestUnitKeyChangesWithRead(t *testing.T) {
	k1, _ := unitKey(baseInputs())
	in := baseInputs()
	in.ReadSet[0].SHA256 = strptr("sha256:bbb")
	k2, _ := unitKey(in)
	if k1 == k2 {
		t.Fatal("key unchanged after read change")
	}
	in = baseInputs()
	in.ToolchainVersion = "go1.26"
	k3, _ := unitKey(in)
	if k1 == k3 {
		t.Fatal("key unchanged after toolchain change")
	}
	in = baseInputs()
	in.AdapterBuild = "rebuilt"
	k4, _ := unitKey(in)
	if k1 == k4 {
		t.Fatal("key unchanged after adapter rebuild")
	}
}

func TestUnitKeyScanSet(t *testing.T) {
	k1, _ := unitKey(baseInputs())
	in := baseInputs()
	in.ScanSet = append(in.ScanSet, "other/c.go")
	if k2, _ := unitKey(in); k1 != k2 {
		t.Fatal("scanning a file the unit never read changed its key")
	}
	in = baseInputs()
	in.ScanSet = append(in.ScanSet, "go.mod")
	if k3, _ := unitKey(in); k1 == k3 {
		t.Fatal("scanning a file the unit read kept its key")
	}
	in = baseInputs()
	in.Env = []string{"CI=true"}
	if k4, _ := unitKey(in); k1 == k4 {
		t.Fatal("env is part of the key")
	}
}

func TestPruneCache(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	for name, age := range map[string]time.Duration{"old.json": 8 * 24 * time.Hour, "new.json": time.Hour} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	// Loading an old entry marks it used.
	if err := os.WriteFile(filepath.Join(dir, "used.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := now.Add(-8 * 24 * time.Hour)
	if err := os.Chtimes(filepath.Join(dir, "used.json"), old, old); err != nil {
		t.Fatal(err)
	}
	if _, ok := loadCacheEntry(dir, "used"); !ok {
		t.Fatal("used entry not loaded")
	}
	pruneCache(dir, now)
	for name, want := range map[string]bool{"old.json": false, "new.json": true, "used.json": true} {
		_, err := os.Stat(filepath.Join(dir, name))
		if got := err == nil; got != want {
			t.Errorf("%s present = %v, want %v", name, got, want)
		}
	}
}

func TestUnitKeyDropsImmutableRoots(t *testing.T) {
	in := baseInputs()
	toolRoot := filepath.Join(t.TempDir(), "toolchain")
	in.ReadSet = append(in.ReadSet, cacheRead{Path: filepath.Join(toolRoot, "lib", "map.go"), SHA256: strptr("sha256:x")})
	in.ImmutableRoots = []string{toolRoot}
	k1, _ := unitKey(in)
	k2, _ := unitKey(baseInputs())
	if k1 != k2 {
		t.Fatalf("immutable read leaked into key: %s vs %s", k1, k2)
	}
}

func BenchmarkUnitKey(b *testing.B) {
	in := baseInputs()
	in.ReadSet = in.ReadSet[:0]
	for i := 0; i < 1000; i++ {
		in.ReadSet = append(in.ReadSet, cacheRead{Path: "src/f" + string(rune(i)) + ".go", SHA256: strptr("sha256:x")})
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := unitKey(in); err != nil {
			b.Fatal(err)
		}
	}
}

func TestStoreRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cache")
	key := "abc123"
	if err := saveCacheEntry(dir, key, []byte(`{"x":1}`)); err != nil {
		t.Fatal(err)
	}
	data, ok := loadCacheEntry(dir, key)
	if !ok || string(data) != `{"x":1}` {
		t.Fatalf("load %q ok=%v", data, ok)
	}
	if _, ok := loadCacheEntry(dir, "missing"); ok {
		t.Fatal("missing key loaded")
	}
	if !strings.HasSuffix(cacheEntryPath(dir, key), "abc123.json") {
		t.Fatalf("entry dir %s", cacheEntryPath(dir, key))
	}
}
