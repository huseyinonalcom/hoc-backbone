package lifecycle

// §23 performance benchmarks: cold check, warm check (1% files
// changed), and LSP file-local diagnostics on a synthetic scan set.
// File count defaults to the §23 target size (10 000); override with
// BACKBONE_BENCH_FILES for smaller smoke runs. Benchmarks do not run
// under plain `go test`.

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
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
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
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

func benchRepo(b *testing.B, n int) string {
	b.Helper()
	dir := b.TempDir()
	writeBench(b, dir, "go.mod", "module example.com/bench\n\ngo 1.24\n")
	writeBench(b, dir, "backbone.config.mts", fixtureConfig)
	for i := 0; i < n; i++ {
		body := fmt.Sprintf("package src\n\nfunc helper%05d() int { return %d }\n\nfunc run%05d() int { return helper%05d() }\n", i, i, i, i)
		writeBench(b, dir, fmt.Sprintf("src/f%05d.go", i), body)
	}
	return dir
}

func benchRun(dir string, noCache bool) int {
	var stdout, stderr bytes.Buffer
	return Run(Request{
		Command: "check", CWD: dir, NoHousekeeping: true, NoCache: noCache,
		Stdout: &stdout, Stderr: &stderr,
	})
}

func benchHeap(b *testing.B) {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	b.ReportMetric(float64(m.HeapInuse>>20), "heapMB")
}

// Cold check: no harvest cache (--no-cache).
func BenchmarkCheckCold(b *testing.B) {
	benchStage(b)
	dir := benchRepo(b, benchFiles())
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if code := benchRun(dir, true); code != 1 {
			b.Fatalf("cold run exit %d, want 1", code)
		}
	}
	benchHeap(b)
}

// Warm check: cache populated, then 1% of files change between runs
// is modelled by rewriting 1% of sources before the timed loop.
func BenchmarkCheckWarm(b *testing.B) {
	benchStage(b)
	n := benchFiles()
	dir := benchRepo(b, n)
	if code := benchRun(dir, false); code != 1 {
		b.Fatalf("priming run exit %d, want 1", code)
	}
	changed := n / 100
	if changed < 1 {
		changed = 1
	}
	for i := 0; i < changed; i++ {
		body := fmt.Sprintf("package src\n\nfunc helper%05d() int { return %d }\n\nfunc run%05d() int { return helper%05d() }\n", i, i+1000000, i, i)
		writeBench(b, dir, fmt.Sprintf("src/f%05d.go", i), body)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if code := benchRun(dir, false); code != 1 {
			b.Fatalf("warm run exit %d, want 1", code)
		}
	}
	benchHeap(b)
}

// LSP file-local diagnostics: full pipeline over buffer overlays
// (cache disabled for overlay runs, §23).
func BenchmarkLSPLocal(b *testing.B) {
	benchStage(b)
	n := benchFiles()
	dir := benchRepo(b, n)
	if code := benchRun(dir, false); code != 1 {
		b.Fatalf("priming run exit %d, want 1", code)
	}
	target := filepath.Join(dir, "src", "f00000.go")
	overlay := map[string][]byte{
		target: []byte("package src\n\nfunc helper00000() int { return 42 }\n\nfunc run00000() int { return helper00000() }\n"),
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, err := FullRunLSP(dir, overlay, false, nil)
		if err != nil {
			b.Fatal(err)
		}
		if out == nil || out.Empty {
			b.Fatalf("unexpected LSP output %+v", out)
		}
	}
	benchHeap(b)
}
