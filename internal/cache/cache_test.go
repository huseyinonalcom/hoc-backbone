package cache

import (
	"path/filepath"
	"strings"
	"testing"
)

func strptr(s string) *string { return &s }

func baseInputs() HarvestKeyInputs {
	return HarvestKeyInputs{
		ReadSet: []Read{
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
	k1, err := UnitKey(baseInputs())
	if err != nil {
		t.Fatal(err)
	}
	in2 := baseInputs()
	// Order must not matter.
	in2.ReadSet[0], in2.ReadSet[2] = in2.ReadSet[2], in2.ReadSet[0]
	in2.ScanSet[0], in2.ScanSet[1] = in2.ScanSet[1], in2.ScanSet[0]
	in2.Env[0], in2.Env[1] = in2.Env[1], in2.Env[0]
	k2, err := UnitKey(in2)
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
	k1, _ := UnitKey(baseInputs())
	in := baseInputs()
	in.ReadSet[0].SHA256 = strptr("sha256:bbb")
	k2, _ := UnitKey(in)
	if k1 == k2 {
		t.Fatal("key unchanged after read change")
	}
	in = baseInputs()
	in.ToolchainVersion = "go1.26"
	k3, _ := UnitKey(in)
	if k1 == k3 {
		t.Fatal("key unchanged after toolchain change")
	}
}

func TestUnitKeyDropsImmutableRoots(t *testing.T) {
	in := baseInputs()
	toolRoot := filepath.Join(t.TempDir(), "toolchain")
	in.ReadSet = append(in.ReadSet, Read{Path: filepath.Join(toolRoot, "lib", "map.go"), SHA256: strptr("sha256:x")})
	in.ImmutableRoots = []string{toolRoot}
	k1, _ := UnitKey(in)
	k2, _ := UnitKey(baseInputs())
	if k1 != k2 {
		t.Fatalf("immutable read leaked into key: %s vs %s", k1, k2)
	}
}

func BenchmarkUnitKey(b *testing.B) {
	in := baseInputs()
	in.ReadSet = in.ReadSet[:0]
	for i := 0; i < 1000; i++ {
		in.ReadSet = append(in.ReadSet, Read{Path: "src/f" + string(rune(i)) + ".go", SHA256: strptr("sha256:x")})
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := UnitKey(in); err != nil {
			b.Fatal(err)
		}
	}
}

func TestStoreRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cache")
	key := "abc123"
	if err := SaveEntry(dir, key, []byte(`{"x":1}`)); err != nil {
		t.Fatal(err)
	}
	data, ok := LoadEntry(dir, key)
	if !ok || string(data) != `{"x":1}` {
		t.Fatalf("load %q ok=%v", data, ok)
	}
	if _, ok := LoadEntry(dir, "missing"); ok {
		t.Fatal("missing key loaded")
	}
	if !strings.HasSuffix(EntryDir(dir, key), "abc123.json") {
		t.Fatalf("entry dir %s", EntryDir(dir, key))
	}
}
