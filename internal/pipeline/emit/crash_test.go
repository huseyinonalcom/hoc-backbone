package emit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
)

// The crash report lists contained kernel faults sorted by
// (file, range.start, id), absent values first.
func TestWriteCrashReport(t *testing.T) {
	dir := t.TempDir()
	rng := &ir.Range{Start: ir.Pos{3, 1}, End: ir.Pos{3, 5}}
	doc := &ir.IR{
		Meta: ir.Meta{
			RunID:    "run42",
			Kernel:   ir.Kernel{Name: "backbone", Version: "0.0.1"},
			Adapters: []ir.AdapterInfo{{Language: "go", Adapter: "backbone-adapter-go", AdapterVersion: "0.0.1", Protocol: 2}},
		},
		Files: []ir.FileEntry{{
			Path: "src/a.go", Language: "go",
			Errors: []ir.ErrorEntry{
				{Class: "kernel", ID: "backbone/adapter/crash", Range: rng, Detail: "adapter exited"},
				{Class: "code", ID: "backbone/go/syntax", Detail: "not a fault"},
			},
		}},
		Errors: []ir.DocError{{Class: "kernel", ID: "backbone/kernel/invariant", Detail: "doc fault"}},
	}
	crashes := map[string]ir.FaultDetail{"go": {Message: "adapter harvest exited: exit status 2", Stderr: "panic: boom"}}
	if terr := writeCrashReport(dir, doc, crashes); terr != nil {
		t.Fatal(terr)
	}
	b, err := os.ReadFile(filepath.Join(dir, ".backbone", "artifacts", "crash", "run42.json"))
	if err != nil {
		t.Fatal(err)
	}
	var report ir.CrashReport
	if err := json.Unmarshal(b, &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Faults) != 3 {
		t.Fatalf("faults = %d, want 3: %s", len(report.Faults), b)
	}
	lang := report.Faults[0]
	if lang.ID != "backbone/adapter/crash" || lang.File != "" || lang.Detail.Stderr != "panic: boom" || lang.Detail.Adapter == nil || lang.Detail.Adapter.Language != "go" {
		t.Fatalf("per-adapter crash fault must carry stderr and sort first: %+v", lang)
	}
	if report.Faults[1].ID != "backbone/kernel/invariant" || report.Faults[1].File != "" {
		t.Fatalf("absent-file faults must sort first: %+v", report.Faults[1])
	}
	f := report.Faults[2]
	if f.Detail.Stderr != "" {
		t.Fatalf("per-file crash fault must not repeat stderr: %+v", f.Detail)
	}
	if f.ID != "backbone/adapter/crash" || f.File != "src/a.go" {
		t.Fatalf("second fault = %+v", f)
	}
	if f.Detail.Adapter == nil || f.Detail.Adapter.Language != "go" || f.Detail.Adapter.AdapterVersion != "0.0.1" {
		t.Fatalf("adapter detail = %+v", f.Detail.Adapter)
	}
	if report.Meta.RunID != "run42" {
		t.Fatalf("meta runId = %q", report.Meta.RunID)
	}
}
