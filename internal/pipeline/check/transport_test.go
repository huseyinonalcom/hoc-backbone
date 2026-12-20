package check

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"testing"
	"time"

	"github.com/huseyinonalcom/hoc-backbone/internal/pipeline/lsprun"
)

var runIDRe = regexp.MustCompile(`"runId":"[^"]*"`)

func firstDiff(a, b []byte) string {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		if a[i] != b[i] {
			lo := i - 120
			if lo < 0 {
				lo = 0
			}
			hi := i + 200
			if hi > len(a) {
				hi = len(a)
			}
			return string(a[lo:hi])
		}
	}
	return string(a)
}

func normalized(t *testing.T, dir, rel string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return runIDRe.ReplaceAll(b, []byte(`"runId":"X"`))
}

// TestTransportWarmEqualsCold stages the bridge plus the real Go
// adapter payload and drives check through transport + harvest
// cache.
func TestTransportWarmEqualsCold(t *testing.T) {
	if testing.Short() {
		t.Skip("skip slow adapter build")
	}
	repoRoot := filepath.Join("..", "..", "..")
	stage := t.TempDir()
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	payloadDir := filepath.Join(stage, "adapters", "go")
	if err := os.MkdirAll(payloadDir, 0o755); err != nil {
		t.Fatal(err)
	}
	build := func(out, pkg, workdir string) {
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", out, pkg)
		cmd.Dir = workdir
		if o, err := cmd.CombinedOutput(); err != nil {
			t.Skipf("cannot build %s: %v\n%s", pkg, err, o)
		}
	}
	build(filepath.Join(payloadDir, "backbone-adapter-go"+ext), "./cmd/backbone-adapter-go", filepath.Join(repoRoot, "adapters", "go"))
	bridge := filepath.Join(stage, "adapter-bridge"+ext)
	build(bridge, "./cmd/adapter-bridge", filepath.Join(repoRoot, "adapter-bridge"))
	t.Setenv("BACKBONE_ADAPTER_BRIDGE", bridge)

	dir := t.TempDir()
	writeFixture(t, dir, "go.mod", "module example.com/fixture\n\ngo 1.24\n")
	writeFixture(t, dir, "src/a.go", "package src\n\nfunc helper() int { return 1 }\n")
	writeFixture(t, dir, "src/b.go", "package src\n\nfunc run() int { return helper() }\n")
	writeFixture(t, dir, "backbone.config.mts", fixtureConfig)

	run := func(noCache bool) int {
		var stdout, stderr bytes.Buffer
		return Run(Request{
			Command: "check", CWD: dir, NoHousekeeping: true, NoCache: noCache,
			Stdout: &stdout, Stderr: &stderr, Observe: testObserve,
		})
	}
	// Cold run populates the cache.
	if code := run(false); code != 1 {
		t.Fatalf("cold exit %d (want rule violation 1)", code)
	}
	coldIR := normalized(t, dir, ".backbone/artifacts/ir/ir.json")
	coldEval := normalized(t, dir, ".backbone/artifacts/eval/evaluation.json")
	entries, err := filepath.Glob(filepath.Join(dir, ".backbone", "cache", "harvest", "*.json"))
	if err != nil || len(entries) == 0 {
		t.Fatalf("cache entries %v err %v", entries, err)
	}
	// Warm run reuses entries; artifacts must match cold.
	if code := run(false); code != 1 {
		t.Fatalf("warm exit %d", code)
	}
	if got := normalized(t, dir, ".backbone/artifacts/ir/ir.json"); !bytes.Equal(got, coldIR) {
		t.Fatalf("warm IR differs from cold:\nwarm %s\ncold %s", got, coldIR)
	}
	if got := normalized(t, dir, ".backbone/artifacts/eval/evaluation.json"); !bytes.Equal(got, coldEval) {
		t.Fatalf("warm evaluation differs from cold")
	}
	// --no-cache must also match.
	if code := run(true); code != 1 {
		t.Fatalf("no-cache exit %d", code)
	}
	if got := normalized(t, dir, ".backbone/artifacts/ir/ir.json"); !bytes.Equal(got, coldIR) {
		t.Fatalf("no-cache IR differs from cold:\n%s\n---cold---\n%s", firstDiff(got, coldIR), firstDiff(coldIR, got))
	}
	// Meta must name the external Go adapter.
	if !bytes.Contains(coldIR, []byte(`"adapter":"backbone-adapter-go"`)) {
		t.Fatalf("IR meta missing external adapter:\n%s", coldIR)
	}
}

// TestTransportManifestInvocationCounts verifies C12: with a harvest
// manifest on disk, an unchanged warm run spawns zero adapter
// processes and a one-file edit spawns exactly one (emit, no probe).
func TestTransportManifestInvocationCounts(t *testing.T) {
	if testing.Short() {
		t.Skip("skip slow adapter build")
	}
	repoRoot := filepath.Join("..", "..", "..")
	stage := t.TempDir()
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	payloadDir := filepath.Join(stage, "adapters", "go")
	if err := os.MkdirAll(payloadDir, 0o755); err != nil {
		t.Fatal(err)
	}
	build := func(out, pkg, workdir string) {
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", out, pkg)
		cmd.Dir = workdir
		if o, err := cmd.CombinedOutput(); err != nil {
			t.Skipf("cannot build %s: %v\n%s", pkg, err, o)
		}
	}
	build(filepath.Join(payloadDir, "backbone-adapter-go"+ext), "./cmd/backbone-adapter-go", filepath.Join(repoRoot, "adapters", "go"))
	bridge := filepath.Join(stage, "adapter-bridge"+ext)
	build(bridge, "./cmd/adapter-bridge", filepath.Join(repoRoot, "adapter-bridge"))
	t.Setenv("BACKBONE_ADAPTER_BRIDGE", bridge)

	dir := t.TempDir()
	writeFixture(t, dir, "go.mod", "module example.com/fixture\n\ngo 1.24\n")
	writeFixture(t, dir, "src/a.go", "package src\n\nfunc helper() int { return 1 }\n")
	writeFixture(t, dir, "src/b.go", "package src\n\nfunc run() int { return helper() }\n")
	writeFixture(t, dir, "backbone.config.mts", fixtureConfig)

	var adapterCalls int
	var kinds []string
	harvestObserver = func(kind string, _ int, _ time.Duration) {
		if kind != "rehash" {
			adapterCalls++
			kinds = append(kinds, kind)
		}
	}
	t.Cleanup(func() { harvestObserver = nil })

	run := func() int {
		adapterCalls = 0
		kinds = nil
		var stdout, stderr bytes.Buffer
		return Run(Request{
			Command: "check", CWD: dir, NoHousekeeping: true,
			Stdout: &stdout, Stderr: &stderr, Observe: testObserve,
		})
	}

	// 1. Cold run: 1 full call populates unit cache and manifest.
	if code := run(); code != 1 {
		t.Fatalf("cold exit %d, want 1", code)
	}
	if adapterCalls != 1 {
		t.Fatalf("cold adapter calls = %d (%v), want 1", adapterCalls, kinds)
	}

	// 2. Unchanged warm run: 0 adapter calls.
	if code := run(); code != 1 {
		t.Fatalf("warm unchanged exit %d, want 1", code)
	}
	if adapterCalls != 0 {
		t.Fatalf("warm unchanged adapter calls = %d (%v), want 0", adapterCalls, kinds)
	}

	// 3. One-file edit: 1 emit call (no probe).
	writeFixture(t, dir, "src/a.go", "package src\n\nfunc helper() int { return 2 }\n")
	if code := run(); code != 1 {
		t.Fatalf("warm edited exit %d, want 1", code)
	}
	if adapterCalls != 1 || len(kinds) != 1 || kinds[0] != "emit" {
		t.Fatalf("warm edited adapter calls = %d (%v), want 1 [emit]", adapterCalls, kinds)
	}

	// 4. Subsequent unchanged run after edit: back to 0 adapter calls.
	if code := run(); code != 1 {
		t.Fatalf("post-edit unchanged exit %d, want 1", code)
	}
	if adapterCalls != 0 {
		t.Fatalf("post-edit unchanged adapter calls = %d (%v), want 0", adapterCalls, kinds)
	}

	// 5. Buffer run: only the overlaid unit is harvested (1 emit), and
	// the cache is read, not written.
	adapterCalls, kinds = 0, nil
	overlay := map[string][]byte{
		filepath.Join(dir, "src", "a.go"): []byte("package src\n\nfunc helper() int { return 3 }\n"),
	}
	if _, err := lsprun.FullRun(lsprun.Request{Root: dir, Overlays: overlay, Observe: testObserve}); err != nil {
		t.Fatal(err)
	}
	if adapterCalls != 1 || len(kinds) != 1 || kinds[0] != "emit" {
		t.Fatalf("buffer run adapter calls = %d (%v), want 1 [emit]", adapterCalls, kinds)
	}
	if code := run(); code != 1 {
		t.Fatalf("post-buffer exit %d, want 1", code)
	}
	if adapterCalls != 0 {
		t.Fatalf("post-buffer adapter calls = %d (%v), want 0: the buffer run wrote the cache", adapterCalls, kinds)
	}

	// 6. A new package: 1 emit for its file, every other unit replays.
	writeFixture(t, dir, "src/pkg/c.go", "package pkg\n\nfunc C() int { return 3 }\n")
	if code := run(); code != 1 {
		t.Fatalf("new package exit %d, want 1", code)
	}
	if adapterCalls != 1 || len(kinds) != 1 || kinds[0] != "emit" {
		t.Fatalf("new package adapter calls = %d (%v), want 1 [emit]", adapterCalls, kinds)
	}

	// 7. Removing that package: 1 probe refreshes the package records.
	if err := os.RemoveAll(filepath.Join(dir, "src", "pkg")); err != nil {
		t.Fatal(err)
	}
	if code := run(); code != 1 {
		t.Fatalf("removed package exit %d, want 1", code)
	}
	if adapterCalls != 1 || len(kinds) != 1 || kinds[0] != "probe" {
		t.Fatalf("removed package adapter calls = %d (%v), want 1 [probe]", adapterCalls, kinds)
	}
	if code := run(); code != 1 {
		t.Fatalf("post-removal exit %d, want 1", code)
	}
	if adapterCalls != 0 {
		t.Fatalf("post-removal adapter calls = %d (%v), want 0", adapterCalls, kinds)
	}
}
