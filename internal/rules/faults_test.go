package rules

import (
	"strings"
	"testing"

	"github.com/huseyinonalcom/hoc-backbone/internal/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/ir"
)

func faultDoc() *ir.IR {
	rng := &ir.Range{Start: ir.Pos{1, 1}, End: ir.Pos{1, 2}}
	return &ir.IR{
		Files: []ir.FileEntry{{
			Path: "src/a.go",
			Errors: []ir.ErrorEntry{
				{Class: "code", ID: "backbone/go/syntax", Range: rng, Detail: "expected ';'"},
				{Class: "kernel", ID: "backbone/adapter/crash", Range: rng, Detail: "adapter exited"},
				{Class: "kernel", ID: "backbone/kernel/invariant", Detail: "broken invariant"},
			},
		}},
		Errors: []ir.DocError{{Class: "kernel", ID: "backbone/kernel/invariant", Detail: "doc fault"}},
	}
}

func byRuleID(results []ir.Result, id string) []ir.Result {
	var out []ir.Result
	for _, r := range results {
		if r.RuleID == id {
			out = append(out, r)
		}
	}
	return out
}

// §15.4: many kernel faults aggregate into exactly one
// backbone/kernel-fault result with no subjects and the fixed
// message; fault entries stay on the IR files.
func TestDependencyMissingDedupeAndMessage15_3(t *testing.T) {
	cfg := &config.Config{}
	// One entry per (language, specifier) in (path, range) order;
	// message is synthesized, toolchain text stays in Detail.
	rng := func(line, col int) *ir.Range {
		return &ir.Range{Start: ir.Pos{line, col}, End: ir.Pos{line, col + 1}}
	}
	broken := &ir.IR{Files: []ir.FileEntry{
		{Path: "a.ts", Language: "ts", Errors: []ir.ErrorEntry{
			{ID: "backbone/harvest/dependency-missing", Range: rng(1, 1), Detail: "Cannot resolve './gone'"},
			{ID: "backbone/harvest/dependency-missing", Range: rng(2, 1), Detail: "Cannot resolve './gone'"},
			{ID: "backbone/ts/ts2307", Range: rng(3, 1), Detail: "Cannot find module './gone'."},
		}},
		{Path: "b.ts", Language: "ts", Errors: []ir.ErrorEntry{
			{ID: "backbone/harvest/dependency-missing", Range: rng(1, 1), Detail: "Cannot resolve './gone'"},
			{ID: "backbone/harvest/dependency-missing", Range: rng(1, 10), Detail: "Cannot resolve './other'"},
		}},
	}}
	res := DiagnosticResults(broken, cfg, Options{RunID: "r"})
	missing := byRuleID(res, "backbone/harvest/dependency-missing")
	var tsRes *ir.Result
	for i := range res {
		if res[i].RuleID == "backbone/ts/ts2307" {
			tsRes = &res[i]
		}
	}
	if len(missing) != 2 {
		t.Fatalf("dependency-missing results = %d, want 2 (one per specifier)", len(missing))
	}
	if missing[0].File != "a.ts" || missing[0].Message != "A dependency cannot be found." ||
		missing[0].Detail != "Cannot resolve './gone'" {
		t.Errorf("first missing = %+v", missing[0])
	}
	if tsRes == nil || tsRes.Message != "TypeScript reports TS2307 here." ||
		tsRes.Detail != "Cannot find module './gone'." {
		t.Errorf("ts result = %+v", tsRes)
	}
}

func TestKernelFaultAggregation(t *testing.T) {
	cfg := &config.Config{}
	results := DiagnosticResults(faultDoc(), cfg, Options{RunID: "run123"})
	faults := byRuleID(results, "backbone/kernel-fault")
	if len(faults) != 1 {
		t.Fatalf("want exactly 1 aggregated fault result, got %d (%v)", len(faults), results)
	}
	f := faults[0]
	if f.Class != "kernelFault" || f.Severity != "error" {
		t.Fatalf("class/severity = %q/%q, want kernelFault/error", f.Class, f.Severity)
	}
	if f.Message != "Backbone kernel fault: this is a bug in Backbone, not in your code. See the crash report." {
		t.Fatalf("message = %q", f.Message)
	}
	if f.File != "" || f.Range != nil || f.Target != nil || f.BackboneID != "" {
		t.Fatalf("aggregated result must have no subjects: %+v", f)
	}
	for _, want := range []string{"3 kernel fault(s)", "0.0.1", ".backbone/artifacts/crash/run123.json"} {
		if !strings.Contains(f.Detail, want) {
			t.Fatalf("detail %q missing %q", f.Detail, want)
		}
	}
	// Per-entry fault ids produce no results of their own.
	for _, id := range []string{"backbone/adapter/crash", "backbone/kernel/invariant"} {
		if got := byRuleID(results, id); len(got) != 0 {
			t.Fatalf("per-entry fault result for %s must not exist: %v", id, got)
		}
	}
}

// §15.6: brokenCode defaults to warning; off drops results;
// kernelFault severity follows failures.kernelFault.
func TestFailureSeverities(t *testing.T) {
	cfg := &config.Config{}
	results := DiagnosticResults(faultDoc(), cfg, Options{RunID: "r"})
	broken := byRuleID(results, "backbone/go/syntax")
	if len(broken) != 1 || broken[0].Severity != "warning" || broken[0].Class != "brokenCode" {
		t.Fatalf("broken default = %v, want one warning brokenCode", broken)
	}

	cfg.Failures = &config.Failures{BrokenCode: "off", KernelFault: "warning"}
	results = DiagnosticResults(faultDoc(), cfg, Options{RunID: "r"})
	if got := byRuleID(results, "backbone/go/syntax"); len(got) != 0 {
		t.Fatalf("brokenCode off must drop broken results: %v", got)
	}
	faults := byRuleID(results, "backbone/kernel-fault")
	if len(faults) != 1 || faults[0].Severity != "warning" {
		t.Fatalf("kernelFault warning override = %v", faults)
	}
}

// §5.4 step 3: CLI --severity applies to diagnostic warning ids;
// off drops them.
func TestCliSeverityOnWarnings(t *testing.T) {
	cfg := &config.Config{}
	opts := Options{RunID: "r", AssembleWarnings: []DiagWarning{
		{ID: "backbone/config/no-directories", Key: "directories", Message: "none"},
	}}
	results := DiagnosticResults(faultDoc(), cfg, opts)
	got := byRuleID(results, "backbone/config/no-directories")
	if len(got) != 1 || got[0].Severity != "warning" {
		t.Fatalf("default warning = %v", got)
	}

	opts.CliSeverity = map[string]string{"backbone/config/no-directories": "error"}
	got = byRuleID(DiagnosticResults(faultDoc(), cfg, opts), "backbone/config/no-directories")
	if len(got) != 1 || got[0].Severity != "error" {
		t.Fatalf("cli error = %v", got)
	}

	opts.CliSeverity["backbone/config/no-directories"] = "off"
	got = byRuleID(DiagnosticResults(faultDoc(), cfg, opts), "backbone/config/no-directories")
	if len(got) != 0 {
		t.Fatalf("cli off must drop: %v", got)
	}
}
