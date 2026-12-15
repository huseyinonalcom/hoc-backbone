package lifecycle

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/huseyinonalcom/hoc-backbone/internal/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/diagnostics"
	"github.com/huseyinonalcom/hoc-backbone/internal/ir"
)

func writeFixture(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runCheck(t *testing.T, dir string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(Request{
		Command: "check", CWD: dir,
		NoHousekeeping: true,
		Stdout:         &stdout, Stderr: &stderr,
	})
	return stdout.String(), stderr.String(), code
}

const fixtureConfig = `export default {
  nodeTypes: {
    Util: { type: "languagePrimitives.go.function.unexported" },
  },
  directories: [
    { id: "src", path: "src", canContain: ["Util", "languagePrimitives.go.const"] },
  ],
  rules: [
    { id: "no-calls", subject: "Util",
      condition: { canCall: [], edges: ["call"] },
      result: { message: "'{id}' cannot call other units.", severity: "error" } },
  ],
};
`

const fixtureConfigIgnored = `export default {
  nodeTypes: {
    Util: { type: "languagePrimitives.go.function.unexported" },
  },
  directories: [
    { id: "src", path: "src", canContain: ["Util", "languagePrimitives.go.const"] },
  ],
  rules: [
    { id: "no-calls", subject: "Util",
      condition: { canCall: [], edges: ["call"] },
      result: { message: "'{id}' cannot call other units.", severity: "error" } },
  ],
  ignore: [
    { id: "run-calls-helper", declaration: { file: "src/a.go", name: "run" }, rules: ["no-calls"], reason: "test fixture" },
  ],
};
`

// §16.2: an invalid --file mask is a usage error (exit 2), not a
// silently unfiltered run.
func TestInvalidFileMaskUsage16_2(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, "go.mod", "module example.com/fixture\n\ngo 1.24\n")
	writeFixture(t, dir, "src/a.go", "package src\n\nfunc helper() int { return 1 }\n")
	writeFixture(t, dir, "backbone.config.mts", fixtureConfig)
	var stdout, stderr bytes.Buffer
	code := Run(Request{
		Command: "check", CWD: dir, NoHousekeeping: true, File: "src/[ab",
		Stdout: &stdout, Stderr: &stderr,
	})
	if code != 2 || !strings.Contains(stderr.String(), "backbone/tool/usage") {
		t.Fatalf("exit %d, stderr %s; want usage error", code, stderr.String())
	}
}

// §22.2: the markdown report carries result locations and a
// suppressed section.
func TestReportMarkdownLocations22_2(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, "go.mod", "module example.com/fixture\n\ngo 1.24\n")
	writeFixture(t, dir, "src/a.go", "package src\n\nfunc helper() int { return 1 }\n\nfunc run() int { return helper() }\n")
	writeFixture(t, dir, "backbone.config.mts", fixtureConfigIgnored)
	var stdout, stderr bytes.Buffer
	code := Run(Request{
		Command: "report", CWD: dir, NoHousekeeping: true,
		Stdout: &stdout, Stderr: &stderr,
	})
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	md, err := os.ReadFile(filepath.Join(dir, ".backbone", "reports", "backbone-report.md"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(md)
	if !strings.Contains(s, "src/a.go:") {
		t.Fatalf("report must carry the result location:\n%s", s)
	}
	if !strings.Contains(s, "## Suppressed") || !strings.Contains(s, "run-calls-helper") {
		t.Fatalf("report must list the suppressed result with its ignore entry:\n%s", s)
	}
	if !strings.Contains(s, "## Ignore entries") || !strings.Contains(s, "run-calls-helper used (matched 1)") {
		t.Fatalf("report must list ignore-entry facts:\n%s", s)
	}
}

// §15.2: a tool error after successful lowering writes an evaluation
// whose configHash is set and whose meta.runId is the pipeline run
// id; a pre-lowering tool error carries no configHash.
func TestToolErrorEvaluationConfigHash15_2(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, "go.mod", "module example.com/fixture\n\ngo 1.24\n")
	writeFixture(t, dir, "src/a.go", "package src\n\nfunc helper() int { return 1 }\n")
	writeFixture(t, dir, "backbone.config.mts", fixtureConfig)

	var stdout, stderr bytes.Buffer
	code := Run(Request{
		Command: "check", CWD: dir, NoHousekeeping: true,
		Severity: []string{"backbone/kernel-fault=off"},
		Stdout:   &stdout, Stderr: &stderr,
	})
	if code != 2 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	ev, err := os.ReadFile(filepath.Join(dir, ".backbone", "artifacts", "eval", "evaluation.json"))
	if err != nil {
		t.Fatal(err)
	}
	var eval struct {
		ConfigHash string `json:"configHash"`
		ToolError  *struct {
			ID string `json:"id"`
		} `json:"toolError"`
		Meta struct {
			RunID string `json:"runId"`
		} `json:"meta"`
		Results []json.RawMessage `json:"results"`
	}
	if err := json.Unmarshal(ev, &eval); err != nil {
		t.Fatal(err)
	}
	if eval.ToolError == nil || eval.ToolError.ID != "backbone/tool/usage" {
		t.Fatalf("toolError = %+v, want backbone/tool/usage", eval.ToolError)
	}
	if eval.ConfigHash == "" {
		t.Error("post-lowering tool error must carry configHash")
	}
	if eval.Meta.RunID == "" {
		t.Error("tool-error evaluation must carry the pipeline run id")
	}
	if len(eval.Results) != 0 {
		t.Errorf("tool-error evaluation results must be empty, got %d", len(eval.Results))
	}

	// Pre-lowering: a syntactically broken config carries no hash.
	dir2 := t.TempDir()
	writeFixture(t, dir2, "backbone.config.mts", "export default { rules: [\n")
	stdout.Reset()
	stderr.Reset()
	code = Run(Request{
		Command: "check", CWD: dir2, NoHousekeeping: true,
		Stdout: &stdout, Stderr: &stderr,
	})
	if code != 2 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	ev, err = os.ReadFile(filepath.Join(dir2, ".backbone", "artifacts", "eval", "evaluation.json"))
	if err != nil {
		t.Fatal(err)
	}
	var eval2 struct {
		ConfigHash string `json:"configHash"`
	}
	if err := json.Unmarshal(ev, &eval2); err != nil {
		t.Fatal(err)
	}
	if eval2.ConfigHash != "" {
		t.Errorf("pre-lowering tool error must carry no configHash, got %q", eval2.ConfigHash)
	}
}

// §15.2: backbone/tool/crash writes a crash report at
// artifacts/crash/<runId>.json and the evaluation carries the same
// run id.
func TestToolCrashWritesCrashReport15_2(t *testing.T) {
	dir := t.TempDir()
	var stderr bytes.Buffer
	terr := &diagnostics.ToolError{ID: "backbone/tool/crash", Message: "boom"}
	code := fail(Request{Command: "check"}, &stderr, terr, dir, "sha256:abc", "run123")
	if code != 2 {
		t.Fatalf("exit %d", code)
	}
	report, err := os.ReadFile(filepath.Join(dir, ".backbone", "artifacts", "crash", "run123.json"))
	if err != nil {
		t.Fatalf("crash report missing: %v", err)
	}
	if !bytes.Contains(report, []byte(`"id":"backbone/tool/crash"`)) {
		t.Fatalf("crash report must name the crash: %s", report)
	}
	ev, err := os.ReadFile(filepath.Join(dir, ".backbone", "artifacts", "eval", "evaluation.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(ev, []byte(`"runId":"run123"`)) || !bytes.Contains(ev, []byte(`"configHash":"sha256:abc"`)) {
		t.Fatalf("evaluation must carry run id and config hash: %s", ev)
	}
}

// §14.5: ignore list honours --rule and --format json.
func TestIgnoreListFlags14_5(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, "go.mod", "module example.com/fixture\n\ngo 1.24\n")
	writeFixture(t, dir, "src/a.go", "package src\n\nfunc helper() int { return 1 }\n\nfunc run() int { return helper() }\n")
	writeFixture(t, dir, "backbone.config.mts", fixtureConfigIgnored)

	run := func(req Request) (string, int) {
		var stdout, stderr bytes.Buffer
		req.CWD = dir
		req.NoHousekeeping = true
		req.Stdout = &stdout
		req.Stderr = &stderr
		code := Run(req)
		if code != 0 {
			t.Fatalf("exit %d, stderr %s", code, stderr.String())
		}
		return stdout.String(), code
	}

	out, _ := run(Request{Command: "ignore", Rule: "no-calls"})
	if !strings.Contains(out, "run-calls-helper used 1") {
		t.Fatalf("--rule no-calls output = %q", out)
	}
	out, _ = run(Request{Command: "ignore", Rule: "other-rule"})
	if strings.Contains(out, "run-calls-helper") {
		t.Fatalf("--rule other-rule must filter the entry out: %q", out)
	}
	out, _ = run(Request{Command: "ignore", Format: "json"})
	var rows []struct {
		ID      string `json:"id"`
		Status  string `json:"status"`
		Matched int    `json:"matched"`
	}
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("--format json output is not JSON: %v (%q)", err, out)
	}
	if len(rows) != 1 || rows[0].ID != "run-calls-helper" || rows[0].Status != "used" || rows[0].Matched != 1 {
		t.Fatalf("json rows = %+v", rows)
	}
}

// §14.4: a partial run must not compute stale facts or evaluate
// on:"ignoreEntry" rules that read them; a full run does both.
func TestPartialRunSkipsStale14_4(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, "go.mod", "module example.com/fixture\n\ngo 1.24\n")
	writeFixture(t, dir, "src/a.go", "package src\n\nfunc helper() int { return 1 }\n\nfunc run() int { return helper() }\n")
	writeFixture(t, dir, "backbone.config.mts", `export default {
  nodeTypes: {
    Util: { type: "languagePrimitives.go.function.unexported" },
  },
  directories: [
    { id: "src", path: "src", canContain: ["Util", "languagePrimitives.go.const"] },
  ],
  rules: [
    { id: "no-calls", subject: "Util",
      condition: { canCall: [], edges: ["call"] },
      result: { message: "'{id}' cannot call other units.", severity: "error" } },
    { id: "stale-watch", on: "ignoreEntry",
      condition: { where: { operand: "ignoreEntry.status", op: "equals", value: "stale" } },
      result: { message: "stale ignore entry '{id}'", severity: "warning" } },
  ],
  ignore: [
    { id: "never", declaration: { file: "src/a.go", name: "helper" }, rules: ["no-calls"], reason: "test fixture" },
  ],
};
`)
	loaded, terr := config.Load(dir)
	if terr != nil {
		t.Fatal(terr.Format())
	}
	if loaded.Empty {
		t.Fatal("fixture config must not load empty")
	}

	full, err := runPipeline(dir, loaded, nil, nil, nil, true, false)
	if err != nil {
		t.Fatal(err)
	}
	foundStale := false
	for _, s := range full.Status {
		if s.ID == "never" && s.Status == "stale" {
			foundStale = true
		}
	}
	if !foundStale {
		t.Fatalf("full run status = %v, want never=stale", full.Status)
	}
	foundWatch := false
	for _, r := range full.Kept {
		if r.RuleID == "stale-watch" {
			foundWatch = true
		}
	}
	if !foundWatch {
		t.Fatal("full run must evaluate the on:ignoreEntry rule over the stale fact")
	}

	part, err := runPipeline(dir, loaded, nil, nil, nil, true, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range part.Status {
		if s.Status == "stale" {
			t.Fatalf("partial run computed stale: %v", part.Status)
		}
	}
	for _, r := range part.Kept {
		if r.RuleID == "stale-watch" {
			t.Fatal("partial run evaluated an on:ignoreEntry rule")
		}
	}
}

// §2.3 + §3.7: a non-empty config with no non-ignore directory
// entry scans nothing, writes the note, and reports exactly one
// no-directories warning. A config whose entries match no files
// gets neither.
func TestNoDirectoriesWarningAndNote(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, "backbone.config.mts", `export default {
  nodeTypes: { Util: { type: "languagePrimitives.go.function.unexported" } },
  directories: [{ id: "gen", path: "gen", ignore: true }],
  rules: [],
};
`)
	_, stderr, code := runCheck(t, dir)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr)
	}
	ev, err := os.ReadFile(filepath.Join(dir, ".backbone", "artifacts", "eval", "evaluation.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(ev, []byte(`"ruleId":"backbone/config/no-directories"`)) {
		t.Fatalf("evaluation should carry the no-directories warning: %s", ev)
	}
	if !bytes.Contains(ev, []byte(`"key":"directories"`)) {
		t.Fatalf("warning target key should be directories: %s", ev)
	}
	note, err := os.ReadFile(filepath.Join(dir, ".backbone", "NOTE.md"))
	if err != nil {
		t.Fatal(err)
	}
	wantNote := "# Backbone: nothing is scanned yet\n" +
		"\n" +
		"Backbone scans only what backbone.config.mts declares. Add at least one\n" +
		"entry to \"directories\" and declare the node types to track in \"nodeTypes\"\n" +
		"(a tracked type or a language primitive such as\n" +
		"\"languagePrimitives.ts.function.exported\").\n"
	if string(note) != wantNote {
		t.Fatalf("NOTE.md bytes differ from §3.7:\n%q", note)
	}

	// Entries that match no files: no note, no warning.
	writeFixture(t, dir, "backbone.config.mts", `export default {
  nodeTypes: { Util: { type: "languagePrimitives.go.function.unexported" } },
  directories: [{ id: "missing", path: "nope", canNotContain: [] }],
  rules: [],
};
`)
	_, stderr, code = runCheck(t, dir)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr)
	}
	ev, err = os.ReadFile(filepath.Join(dir, ".backbone", "artifacts", "eval", "evaluation.json"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(ev, []byte("no-directories")) {
		t.Fatalf("matching-nothing entries must not warn: %s", ev)
	}
	if _, err := os.Stat(filepath.Join(dir, ".backbone", "NOTE.md")); !os.IsNotExist(err) {
		t.Fatalf("NOTE.md must be deleted when directories exist (stat err %v)", err)
	}
}

// §15.5: the crash report lists contained kernel faults sorted by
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
	if terr := writeCrashReport(dir, doc); terr != nil {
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
	if len(report.Faults) != 2 {
		t.Fatalf("faults = %d, want 2: %s", len(report.Faults), b)
	}
	if report.Faults[0].ID != "backbone/kernel/invariant" || report.Faults[0].File != "" {
		t.Fatalf("absent-file fault must sort first: %+v", report.Faults[0])
	}
	f := report.Faults[1]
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

// §5.4 step 3: naming a restricted id in --severity is a usage
// error (exit 2); an unknown id is a stale-reference warning.
func TestSeverityRestrictedAndUnknown(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, "go.mod", "module example.com/fixture\n\ngo 1.24\n")
	writeFixture(t, dir, "src/a.go", "package src\n\nfunc helper() int { return 1 }\n\nfunc run() int { return helper() }\n")
	writeFixture(t, dir, "backbone.config.mts", fixtureConfig)

	var stdout, stderr bytes.Buffer
	code := Run(Request{
		Command: "check", CWD: dir, NoHousekeeping: true,
		Severity: []string{"backbone/kernel-fault=error"},
		Stdout:   &stdout, Stderr: &stderr,
	})
	if code != 2 || !strings.Contains(stderr.String(), "backbone/tool/usage") {
		t.Fatalf("restricted severity: exit %d, stderr %q", code, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = Run(Request{
		Command: "check", CWD: dir, NoHousekeeping: true,
		Severity: []string{"no-such-rule=error"},
		Stdout:   &stdout, Stderr: &stderr,
	})
	if code != 1 {
		t.Fatalf("unknown severity id: exit %d, stderr %s", code, stderr.String())
	}
	ev, err := os.ReadFile(filepath.Join(dir, ".backbone", "artifacts", "eval", "evaluation.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(ev, []byte(`"ruleId":"backbone/config/stale-reference"`)) {
		t.Fatalf("want stale-reference result: %s", ev)
	}
	if !bytes.Contains(ev, []byte(`"key":"no-such-rule","kind":"cli"`)) {
		t.Fatalf("want cli target for stale-reference: %s", ev)
	}
}

func TestCheckNonEmptyGoFixture(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, "go.mod", "module example.com/fixture\n\ngo 1.24\n")
	writeFixture(t, dir, "src/a.go", "package src\n\nconst Answer = 42\n\nfunc helper() int { return 1 }\n\nfunc run() int { return helper() }\n")
	writeFixture(t, dir, "backbone.config.mts", fixtureConfig)

	stdout, stderr, code := runCheck(t, dir)
	if code != 1 {
		t.Fatalf("exit %d, stdout %q, stderr %s", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "no-calls") {
		t.Fatalf("stdout %q should name the rule", stdout)
	}
	ev, err := os.ReadFile(filepath.Join(dir, ".backbone", "artifacts", "eval", "evaluation.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(ev, []byte(`"ruleId":"no-calls"`)) {
		t.Fatalf("evaluation %s should contain the no-calls result", ev)
	}
	if !bytes.Contains(ev, []byte(`"irVersion":"1.0"`)) {
		t.Fatalf("evaluation %s should declare irVersion", ev)
	}
	irDoc, err := os.ReadFile(filepath.Join(dir, ".backbone", "artifacts", "ir", "ir.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(irDoc, []byte("decl:src/a.go#run")) {
		t.Fatalf("ir.json %s should contain the run node", irDoc)
	}
	mmd, err := os.ReadFile(filepath.Join(dir, ".backbone", "artifacts", "graph", "graph.mmd"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(mmd, []byte("decl:src/a.go#35;run")) {
		t.Fatalf("graph.mmd %s should contain the escaped run vertex", mmd)
	}

	// The ignore entry suppresses the result: exit 0, one suppressed.
	writeFixture(t, dir, "backbone.config.mts", fixtureConfigIgnored)
	stdout, stderr, code = runCheck(t, dir)
	if code != 0 {
		t.Fatalf("ignored run: exit %d, stdout %q, stderr %s", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "0 error(s), 0 warning(s), 0 info(s), 1 suppressed") {
		t.Fatalf("ignored run stdout %q", stdout)
	}
	ev, err = os.ReadFile(filepath.Join(dir, ".backbone", "artifacts", "eval", "evaluation.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(ev, []byte(`"id":"run-calls-helper","matched":1,"status":"used"`)) {
		t.Fatalf("evaluation %s should show the used ignore entry", ev)
	}
}
