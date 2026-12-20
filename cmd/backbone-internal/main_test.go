package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/note"
	"github.com/huseyinonalcom/hoc-backbone/internal/pipeline/check"
)

func TestEmptyConfigCheck(t *testing.T) {
	dir := t.TempDir()
	// Force the untyped template: the nearest backbone package.json
	// wins its resolution, and its entry does not exist.
	pkgDir := filepath.Join(dir, "node_modules", "hoc-backbone")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "package.json"),
		[]byte(`{"name":"backbone","version":"0.0.1","exports":{".":"./missing.mjs"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := run(t, dir, nil, "check")
	if code != 0 {
		t.Fatalf("exit %d stderr %s", code, stderr)
	}
	if stdout != "" || stderr != "" {
		t.Fatalf("stdout %q stderr %q", stdout, stderr)
	}
	assertFile(t, filepath.Join(dir, ".backbone", "NOTE.md"), note.NoteMD)
	assertFile(t, filepath.Join(dir, config.FileName), config.UntypedTemplate)
	assertFile(t, filepath.Join(dir, ".gitignore"), "# >>> backbone (managed) >>>\n.backbone/\nbackbone.config.mts\n# <<< backbone (managed) <<<\n")
	assertFile(t, filepath.Join(dir, ".backbone", "artifacts", "config", "config.json"), "{}\n")
	if _, err := os.Stat(filepath.Join(dir, ".backbone", "types", "repo.d.ts")); !os.IsNotExist(err) {
		t.Fatal("repo.d.ts should not exist")
	}
	if _, err := os.Stat(filepath.Join(dir, ".backbone", "reports")); !os.IsNotExist(err) {
		t.Fatal("reports/ should not exist")
	}
	irBytes := mustRead(t, filepath.Join(dir, ".backbone", "artifacts", "ir", "ir.json"))
	var doc map[string]any
	if err := json.Unmarshal(irBytes, &doc); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"files", "nodes", "edges", "imports"} {
		arr, ok := doc[key].([]any)
		if !ok || len(arr) != 0 {
			t.Fatalf("%s = %#v", key, doc[key])
		}
	}
	derived := doc["derived"].(map[string]any)
	for _, key := range []string{"brokenCodeCount", "harvestErrorCount", "kernelFaultCount"} {
		if derived[key].(float64) != 0 {
			t.Fatalf("%s = %v", key, derived[key])
		}
	}
	if doc["configHash"] == "" {
		t.Fatal("missing configHash")
	}
	meta := doc["meta"].(map[string]any)
	if meta["stage"] != "final" {
		t.Fatalf("stage %v", meta["stage"])
	}
	assertFile(t, filepath.Join(dir, ".backbone", "artifacts", "graph", "graph.mmd"), ir.EmptyGraphMMD)
	assertFile(t, filepath.Join(dir, ".backbone", "artifacts", "graph", "graph.dot"), ir.EmptyGraphDOT)
	ev := mustRead(t, filepath.Join(dir, ".backbone", "artifacts", "eval", "evaluation.json"))
	var evaluation map[string]any
	if err := json.Unmarshal(ev, &evaluation); err != nil {
		t.Fatal(err)
	}
	if len(evaluation["results"].([]any)) != 0 || len(evaluation["suppressed"].([]any)) != 0 {
		t.Fatalf("results not empty: %s", ev)
	}
	if _, ok := evaluation["toolError"]; ok {
		t.Fatal("unexpected toolError")
	}

	gitBefore := mustRead(t, filepath.Join(dir, ".gitignore"))
	stdout, stderr, code = run(t, dir, nil, "check")
	if code != 0 || stdout != "" || stderr != "" {
		t.Fatalf("second run exit %d %q %q", code, stdout, stderr)
	}
	if !bytes.Equal(gitBefore, mustRead(t, filepath.Join(dir, ".gitignore"))) {
		t.Fatal("gitignore changed on second run")
	}
}

func TestEmptyConfigCommands(t *testing.T) {
	silent := [][]string{
		{"report"},
		{"ignore", "list"},
		{"check", "--format", "json"},
	}
	for _, args := range silent {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			dir := t.TempDir()
			stdout, stderr, code := run(t, dir, nil, args...)
			if code != 0 || stdout != "" || stderr != "" {
				t.Fatalf("exit %d stdout %q stderr %q", code, stdout, stderr)
			}
			if _, err := os.Stat(filepath.Join(dir, ".backbone", "NOTE.md")); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestEmptyIRPrintsCanonicalLine(t *testing.T) {
	dir := t.TempDir()
	stdout, stderr, code := run(t, dir, nil, "ir")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d stderr %s", code, stderr)
	}
	file := mustRead(t, filepath.Join(dir, ".backbone", "artifacts", "ir", "ir.json"))
	if stdout != string(file) {
		t.Fatalf("stdout does not match ir.json\nstdout %q\nfile %q", stdout, file)
	}
	if strings.Count(stdout, "\n") != 1 || !strings.HasSuffix(stdout, "\n") {
		t.Fatalf("want one JSON line, got %q", stdout)
	}
	if _, err := os.Stat(filepath.Join(dir, ".backbone", "artifacts", "eval", "evaluation.json")); !os.IsNotExist(err) {
		t.Fatal("ir should not write evaluation.json")
	}
}

func TestHousekeepingSkipped(t *testing.T) {
	dir := t.TempDir()
	stdout, stderr, code := run(t, dir, []string{"CI=true"}, "check")
	if code != 0 || stdout != "" || stderr != "" {
		t.Fatalf("exit %d stdout %q stderr %q", code, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, config.FileName)); !os.IsNotExist(err) {
		t.Fatal("CI must not create a config")
	}
	if _, err := os.Stat(filepath.Join(dir, ".gitignore")); !os.IsNotExist(err) {
		t.Fatal("CI must not write .gitignore")
	}
	assertFile(t, filepath.Join(dir, ".backbone", "NOTE.md"), note.NoteMD)
	assertFile(t, filepath.Join(dir, ".backbone", "artifacts", "config", "inputs.json"), "[]\n")
	assertFile(t, filepath.Join(dir, ".backbone", "artifacts", "config", "config.json"), "{}\n")
}

func TestTypedTemplate(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "node_modules", "hoc-backbone"), 0o755); err != nil {
		t.Fatal(err)
	}
	pkgDir := filepath.Join(dir, "node_modules", "hoc-backbone")
	if err := os.WriteFile(filepath.Join(pkgDir, "package.json"), []byte("{\"name\":\"backbone\",\"main\":\"index.js\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "index.js"), []byte("export {};\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, stderr, code := run(t, dir, nil, "check", "--no-cache")
	if code != 0 {
		t.Fatal(stderr)
	}
	assertFile(t, filepath.Join(dir, config.FileName), config.TypedTemplate)
}

func TestNonTemplateRuns(t *testing.T) {
	dir := t.TempDir()
	// Genuinely non-empty after lowering (drops empty arrays, so
	// { rules: [] } alone is empty and succeeds). The directories entry
	// makes it non-empty; the full S2–S11 pipeline now runs.
	cfg := "export default { directories: [{ id: \"src\", path: \"src\", canNotContain: [] }] };\n"
	if err := os.WriteFile(filepath.Join(dir, config.FileName), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	block := "# >>> backbone (managed) >>>\n.backbone/\nbackbone.config.mts\n# <<< backbone (managed) <<<\n"
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(block), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".backbone", "NOTE.md"), []byte("stale\n"), 0o644); err != nil {
		if err := os.MkdirAll(filepath.Join(dir, ".backbone"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, ".backbone", "NOTE.md"), []byte("stale\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	stdout, stderr, code := run(t, dir, nil, "check")
	if code != 0 {
		t.Fatalf("exit %d stderr %s", code, stderr)
	}
	if !strings.Contains(stdout, "0 error(s), 0 warning(s), 0 info(s), 0 suppressed") {
		t.Fatalf("stdout %q", stdout)
	}
	// A non-ignore directory entry exists, so NOTE.md is deleted.
	if _, err := os.Stat(filepath.Join(dir, ".backbone", "NOTE.md")); !os.IsNotExist(err) {
		t.Fatal("NOTE.md should be deleted when a non-ignore directory entry exists")
	}
	if _, err := os.Stat(filepath.Join(dir, ".backbone", "artifacts", "ir", "ir.json")); err != nil {
		t.Fatalf("ir.json should exist: %v", err)
	}
	ev := mustRead(t, filepath.Join(dir, ".backbone", "artifacts", "eval", "evaluation.json"))
	if bytes.Contains(ev, []byte("toolError")) {
		t.Fatalf("evaluation should have no toolError: %s", ev)
	}
	if !bytes.Contains(ev, []byte("configHash")) {
		t.Fatalf("configHash should be present: %s", ev)
	}
	git := string(mustRead(t, filepath.Join(dir, ".gitignore")))
	if strings.Contains(git, "backbone.config.mts") {
		t.Fatalf("config line should be removed: %s", git)
	}
	if !strings.Contains(git, ".backbone/") {
		t.Fatalf("dir ignore should stay: %s", git)
	}
}

func TestUsage(t *testing.T) {
	dir := t.TempDir()
	_, stderr, code := run(t, dir, nil)
	if code != 2 || !strings.Contains(stderr, "backbone/tool/usage") {
		t.Fatalf("exit %d %s", code, stderr)
	}
	stdout, stderr, code := run(t, dir, nil, "--help")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "--ignore-list") {
		t.Fatalf("help exit %d %q %q", code, stdout, stderr)
	}
	_, stderr, code = run(t, dir, nil, "check", "--fail-on", "never")
	if code != 2 || !strings.Contains(stderr, "backbone/tool/usage") {
		t.Fatalf("exit %d %s", code, stderr)
	}
	_, stderr, code = run(t, dir, nil, "check", "--severity", "backbone/kernel-fault=off")
	if code != 2 || !strings.Contains(stderr, "must not name restricted id") {
		t.Fatalf("exit %d %s", code, stderr)
	}
	_, stderr, code = run(t, dir, nil, "ignore")
	if code != 2 {
		t.Fatalf("exit %d %s", code, stderr)
	}
}

func TestReportsDeletedOnEmpty(t *testing.T) {
	dir := t.TempDir()
	reports := filepath.Join(dir, ".backbone", "reports")
	if err := os.MkdirAll(reports, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(reports, "backbone-report.md"), []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, stderr, code := run(t, dir, nil, "report")
	if code != 0 {
		t.Fatal(stderr)
	}
	if _, err := os.Stat(reports); !os.IsNotExist(err) {
		t.Fatal("empty report should delete reports/")
	}
}

// The internal runner modes are --check/--report/--ir/
// --ignore-list/--languages; anything else is a usage error, and the dead --list
// flag is not accepted anywhere.
func TestInternalModeTable(t *testing.T) {
	dir := t.TempDir()
	_, stderr, code := run(t, dir, nil, "frobnicate")
	if code != 2 || !strings.Contains(stderr, "backbone/tool/usage") {
		t.Fatalf("unknown command: exit %d, stderr %q", code, stderr)
	}
	_, stderr, code = run(t, dir, nil, "ignore", "list", "--list")
	if code != 2 || !strings.Contains(stderr, "backbone/tool/usage") {
		t.Fatalf("--list must be rejected: exit %d, stderr %q", code, stderr)
	}
	// check.Run("lsp") is not served there (the server binary
	// dispatches to LSP directly); it is a usage error. Needs a
	// non-empty config: the empty path finishes before the switch.
	if err := os.WriteFile(filepath.Join(dir, "backbone.config.mts"),
		[]byte(`export default { nodeTypes: { Util: { type: "languagePrimitives.go.function.unexported" } }, directories: [{ id: "src", path: "src", canContain: ["Util"] }], rules: [] };`), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, lspErr bytes.Buffer
	code = check.Run(check.Request{
		Command: "lsp", CWD: dir, NoHousekeeping: true,
		Stdout: &stdout, Stderr: &lspErr,
	})
	if code != 2 || !strings.Contains(lspErr.String(), "backbone/tool/usage") {
		t.Fatalf("lifecycle lsp: exit %d, stderr %q", code, lspErr.String())
	}
}

// --languages prints the scanned languages and writes nothing: no
// housekeeping, no artifacts.
func TestLanguages(t *testing.T) {
	dir := t.TempDir()
	stdout, stderr, code := run(t, dir, nil, "--languages")
	if code != 0 || stdout != "" || stderr != "" {
		t.Fatalf("empty config: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	cfg := `export default { directories: [{ id: "src", path: "src", canNotContain: [] }] };` + "\n"
	if err := os.WriteFile(filepath.Join(dir, config.FileName), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"src/a.go", "src/b.ts", "src/c.dart", "other/d.go"} {
		p := filepath.Join(dir, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	stdout, stderr, code = run(t, dir, nil, "--languages")
	if code != 0 || stdout != "dart\ngo\nts\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	for _, p := range []string{".gitignore", ".backbone"} {
		if _, err := os.Stat(filepath.Join(dir, p)); !os.IsNotExist(err) {
			t.Fatalf("%s must not be written (err %v)", p, err)
		}
	}
	_, stderr, code = run(t, dir, nil, "--languages", "--no-cache")
	if code != 2 || !strings.Contains(stderr, "backbone/tool/usage") {
		t.Fatalf("--no-cache: exit %d, stderr %q", code, stderr)
	}
}

// An invalid --file mask is a usage error in the runner.
func TestInvalidFileMask(t *testing.T) {
	dir := t.TempDir()
	_, stderr, code := run(t, dir, nil, "check", "--file", "src/[ab")
	if code != 2 || !strings.Contains(stderr, "backbone/tool/usage") || !strings.Contains(stderr, "--file") {
		t.Fatalf("exit %d, stderr %q; want usage error naming --file", code, stderr)
	}
}

func run(t *testing.T, dir string, env []string, args ...string) (string, string, int) {
	t.Helper()
	if env == nil {
		env = []string{}
	}
	var stdout, stderr bytes.Buffer
	full := internalArgs(args)
	if dir != "" {
		full = append(full, "--root", dir)
	}
	code := Main(full, &stdout, &stderr, env, func() (string, error) { return dir, nil })
	return stdout.String(), stderr.String(), code
}

// internalArgs translates the mode names used in these tests to the
// runner's flag modes.
func internalArgs(args []string) []string {
	if len(args) == 0 {
		return nil
	}
	switch args[0] {
	case "check", "report", "ir":
		return append([]string{"--" + args[0]}, args[1:]...)
	case "ignore":
		if len(args) > 1 && args[1] == "list" {
			return append([]string{"--ignore-list"}, args[2:]...)
		}
	}
	return append([]string{}, args...)
}

func assertFile(t *testing.T, path, want string) {
	t.Helper()
	got := mustRead(t, path)
	if string(got) != want {
		t.Fatalf("%s\n got %q\nwant %q", path, got, want)
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
