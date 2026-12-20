package check

// Performance benchmarks: cold check, warm check (1% files
// changed, and nothing changed), and LSP file-local diagnostics on a
// synthetic scan set. File count defaults to the target size
// (10 000); override with BACKBONE_BENCH_FILES for smaller smoke runs.
// Benchmarks do not run under plain `go test`.
//
// Two layouts: the plain names put every file in one Go package (the
// documented worst case: Go units are packages, so any edit
// invalidates the only unit); the ...Multi names split the files into
// packages of benchPkgFiles files, each package calling the next. The
// Targets apply to the multi-package layout.
//
// Besides ns/op, each benchmark reports adapter calls and milliseconds
// per run by kind (full, probe, emit) and the time spent rehashing
// read sets and loading cache entries (rehash-ms/op).

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/huseyinonalcom/hoc-backbone/internal/pipeline/lsprun"
)

func benchFiles() int {
	if v := os.Getenv("BACKBONE_BENCH_FILES"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return 10000
}

func benchStage(b *testing.B) string {
	b.Helper()
	repoRoot, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		b.Skipf("cannot locate repo root: %v", err)
	}
	stage := b.TempDir()
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	payloadDir := filepath.Join(stage, "adapters", "go")
	if err := os.MkdirAll(payloadDir, 0o755); err != nil {
		b.Skipf("cannot stage adapters: %v", err)
	}
	build := func(out, pkg, workdir string) {
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", out, pkg)
		cmd.Dir = workdir
		if o, err := cmd.CombinedOutput(); err != nil {
			b.Skipf("cannot build %s: %v\n%s", pkg, err, o)
		}
	}
	build(filepath.Join(payloadDir, "backbone-adapter-go"+ext), "./cmd/backbone-adapter-go", filepath.Join(repoRoot, "adapters", "go"))
	bridge := filepath.Join(stage, "adapter-bridge"+ext)
	build(bridge, "./cmd/adapter-bridge", filepath.Join(repoRoot, "adapter-bridge"))
	b.Setenv("BACKBONE_ADAPTER_BRIDGE", bridge)
	return bridge
}

func writeBench(b *testing.B, dir, rel, content string) {
	b.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		b.Fatal(err)
	}
}

type benchLayout int

const (
	singlePackage benchLayout = iota
	multiPackage
)

const benchPkgFiles = 50

const benchConfigMulti = `export default {
  nodeTypes: {
    Util: { type: "languagePrimitives.go.function.unexported" },
  },
  directories: [
    { id: "src", path: "src", canContain: ["Util", "languagePrimitives.go.const", "languagePrimitives.go.function.exported"] },
  ],
  rules: [
    { id: "no-calls", subject: "Util",
      condition: { canCall: [], edges: ["call"] },
      result: { message: "'{id}' cannot call other units.", severity: "error" } },
  ],
};
`

// benchPath is the repo-relative path of file i.
func benchPath(layout benchLayout, i int) string {
	if layout == multiPackage {
		return fmt.Sprintf("src/pkg%03d/f%05d.go", i/benchPkgFiles, i)
	}
	return fmt.Sprintf("src/f%05d.go", i)
}

// benchBody is the source of file i; value changes the helper's
// return so edits change the file bytes. In the multi-package layout
// the first file of each package defines Entry, which calls the next
// package's Entry.
func benchBody(layout benchLayout, i, n, value int) string {
	if layout != multiPackage {
		return fmt.Sprintf("package src\n\nfunc helper%05d() int { return %d }\n\nfunc run%05d() int { return helper%05d() }\n", i, value, i, i)
	}
	pkg := i / benchPkgFiles
	body := fmt.Sprintf("package p%03d\n\n", pkg)
	entry := ""
	if i%benchPkgFiles == 0 {
		if (pkg+1)*benchPkgFiles < n {
			body += fmt.Sprintf("import next \"example.com/bench/src/pkg%03d\"\n\n", pkg+1)
			entry = fmt.Sprintf("\nfunc Entry() int { return next.Entry() + run%05d() }\n", i)
		} else {
			entry = fmt.Sprintf("\nfunc Entry() int { return run%05d() }\n", i)
		}
	}
	return body + fmt.Sprintf("func helper%05d() int { return %d }\n\nfunc run%05d() int { return helper%05d() }\n", i, value, i, i) + entry
}

func benchRepo(b *testing.B, layout benchLayout, n int) string {
	b.Helper()
	dir := b.TempDir()
	writeBench(b, dir, "go.mod", "module example.com/bench\n\ngo 1.24\n")
	cfg := fixtureConfig
	if layout == multiPackage {
		cfg = benchConfigMulti
	}
	writeBench(b, dir, "backbone.config.mts", cfg)
	for i := 0; i < n; i++ {
		writeBench(b, dir, benchPath(layout, i), benchBody(layout, i, n, i))
	}
	return dir
}

func benchRun(dir string, noCache bool) int {
	var stdout, stderr bytes.Buffer
	return Run(Request{
		Command: "check", CWD: dir, NoHousekeeping: true, NoCache: noCache,
		Stdout: &stdout, Stderr: &stderr, Observe: testObserve,
	})
}

func benchHeap(b *testing.B) {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	b.ReportMetric(float64(m.HeapInuse>>20), "heapMB")
}

// harvestStats collects harvestObserver events for one benchmark.
type harvestStats struct {
	calls map[string]int
	dur   map[string]time.Duration
}

func observeHarvest(b *testing.B) *harvestStats {
	s := &harvestStats{}
	s.reset()
	harvestObserver = func(kind string, _ int, d time.Duration) {
		s.calls[kind]++
		s.dur[kind] += d
	}
	b.Cleanup(func() { harvestObserver = nil })
	return s
}

func (s *harvestStats) reset() {
	s.calls = map[string]int{}
	s.dur = map[string]time.Duration{}
}

func (s *harvestStats) report(b *testing.B) {
	kinds := make([]string, 0, len(s.dur))
	for k := range s.dur {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	adapterCalls := 0
	for _, k := range kinds {
		if k != "rehash" {
			adapterCalls += s.calls[k]
			b.ReportMetric(float64(s.calls[k])/float64(b.N), k+"-calls/op")
		}
		b.ReportMetric(float64(s.dur[k].Milliseconds())/float64(b.N), k+"-ms/op")
	}
	b.ReportMetric(float64(adapterCalls)/float64(b.N), "adapter-calls/op")
}

// Cold check: no harvest cache (--no-cache).
func benchCheckCold(b *testing.B, layout benchLayout) {
	benchStage(b)
	dir := benchRepo(b, layout, benchFiles())
	stats := observeHarvest(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if code := benchRun(dir, true); code != 1 {
			b.Fatalf("cold run exit %d, want 1", code)
		}
	}
	b.StopTimer()
	stats.report(b)
	benchHeap(b)
}

// Warm check: cache populated, then the first 1% of files (clustered,
// as a typical edit is) change before every timed run.
func benchCheckWarm(b *testing.B, layout benchLayout) {
	benchStage(b)
	n := benchFiles()
	dir := benchRepo(b, layout, n)
	if code := benchRun(dir, false); code != 1 {
		b.Fatalf("priming run exit %d, want 1", code)
	}
	changed := n / 100
	if changed < 1 {
		changed = 1
	}
	stats := observeHarvest(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		for j := 0; j < changed; j++ {
			writeBench(b, dir, benchPath(layout, j), benchBody(layout, j, n, 1000000*(i+1)+j))
		}
		b.StartTimer()
		if code := benchRun(dir, false); code != 1 {
			b.Fatalf("warm run exit %d, want 1", code)
		}
	}
	b.StopTimer()
	stats.report(b)
	benchHeap(b)
}

// Warm check with nothing changed since the priming run.
func benchCheckWarmUnchanged(b *testing.B, layout benchLayout) {
	benchStage(b)
	dir := benchRepo(b, layout, benchFiles())
	if code := benchRun(dir, false); code != 1 {
		b.Fatalf("priming run exit %d, want 1", code)
	}
	stats := observeHarvest(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if code := benchRun(dir, false); code != 1 {
			b.Fatalf("warm run exit %d, want 1", code)
		}
	}
	b.StopTimer()
	stats.report(b)
	benchHeap(b)
}

// LSP file-local diagnostics: full pipeline over buffer overlays
// (overlay runs read the cache; overlaid units are harvested fresh).
func benchLSPLocal(b *testing.B, layout benchLayout) {
	benchStage(b)
	n := benchFiles()
	dir := benchRepo(b, layout, n)
	if code := benchRun(dir, false); code != 1 {
		b.Fatalf("priming run exit %d, want 1", code)
	}
	target := filepath.Join(dir, filepath.FromSlash(benchPath(layout, 0)))
	overlay := map[string][]byte{
		target: []byte(benchBody(layout, 0, n, 42)),
	}
	stats := observeHarvest(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, err := lsprun.FullRun(lsprun.Request{Root: dir, Overlays: overlay, Observe: testObserve})
		if err != nil {
			b.Fatal(err)
		}
		if out == nil || out.Empty {
			b.Fatalf("unexpected LSP output %+v", out)
		}
	}
	b.StopTimer()
	stats.report(b)
	benchHeap(b)
}

func BenchmarkCheckCold(b *testing.B)          { benchCheckCold(b, singlePackage) }
func BenchmarkCheckWarm(b *testing.B)          { benchCheckWarm(b, singlePackage) }
func BenchmarkCheckWarmUnchanged(b *testing.B) { benchCheckWarmUnchanged(b, singlePackage) }
func BenchmarkLSPLocal(b *testing.B)           { benchLSPLocal(b, singlePackage) }
func BenchmarkCheckColdMulti(b *testing.B)     { benchCheckCold(b, multiPackage) }
func BenchmarkCheckWarmMulti(b *testing.B)     { benchCheckWarm(b, multiPackage) }
func BenchmarkCheckWarmUnchangedMulti(b *testing.B) {
	benchCheckWarmUnchanged(b, multiPackage)
}
func BenchmarkLSPLocalMulti(b *testing.B) { benchLSPLocal(b, multiPackage) }
