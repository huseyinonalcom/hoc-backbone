package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hoc/backbone/internal/config"
	"github.com/hoc/backbone/internal/graph"
	"github.com/hoc/backbone/internal/housekeeping"
)

func TestEmptyConfigCheck(t *testing.T) {
	dir := t.TempDir()
	stdout, stderr, code := run(t, dir, nil, "check")
	if code != 0 {
		t.Fatalf("exit %d stderr %s", code, stderr)
	}
	if stdout != "" || stderr != "" {
		t.Fatalf("stdout %q stderr %q", stdout, stderr)
	}
	assertFile(t, filepath.Join(dir, ".backbone", "NOTE.md"), housekeeping.NoteMD)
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
	assertFile(t, filepath.Join(dir, ".backbone", "artifacts", "graph", "graph.mmd"), string(graph.EmptyMMD()))
	assertFile(t, filepath.Join(dir, ".backbone", "artifacts", "graph", "graph.dot"), string(graph.EmptyDOT()))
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
		{"prep"},
		{"report"},
		{"fix", "--dry-run"},
		{"ignore", "list"},
		{"codegen", "--list"},
		{"lsp"},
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
	assertFile(t, filepath.Join(dir, ".backbone", "NOTE.md"), housekeeping.NoteMD)
	assertFile(t, filepath.Join(dir, ".backbone", "artifacts", "config", "inputs.json"), "[]\n")
	assertFile(t, filepath.Join(dir, ".backbone", "artifacts", "config", "config.json"), "{}\n")
}

func TestTypedTemplate(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "node_modules", "backbone"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, stderr, code := run(t, dir, nil, "check", "--no-cache")
	if code != 0 {
		t.Fatal(stderr)
	}
	assertFile(t, filepath.Join(dir, config.FileName), config.TypedTemplate)
}

func TestNonTemplateStops(t *testing.T) {
	dir := t.TempDir()
	cfg := "export default { rules: [] };\n"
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
	if code != 2 {
		t.Fatalf("exit %d stderr %s", code, stderr)
	}
	if stdout != "" {
		t.Fatalf("stdout %q", stdout)
	}
	if !strings.Contains(stderr, "backbone: error backbone/config/parser-missing:") {
		t.Fatalf("stderr %s", stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, ".backbone", "NOTE.md")); !os.IsNotExist(err) {
		t.Fatal("NOTE.md should be deleted on tool error")
	}
	if _, err := os.Stat(filepath.Join(dir, ".backbone", "artifacts", "ir", "ir.json")); !os.IsNotExist(err) {
		t.Fatal("ir.json should be deleted on tool error")
	}
	ev := mustRead(t, filepath.Join(dir, ".backbone", "artifacts", "eval", "evaluation.json"))
	if !bytes.Contains(ev, []byte(`"id":"backbone/config/parser-missing"`)) {
		t.Fatalf("evaluation %s", ev)
	}
	if bytes.Contains(ev, []byte("configHash")) {
		t.Fatalf("configHash should be absent: %s", ev)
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
	if code != 0 || stderr != "" || !strings.Contains(stdout, "ignore list") {
		t.Fatalf("help exit %d %q %q", code, stdout, stderr)
	}
	_, stderr, code = run(t, dir, nil, "check", "--fail-on", "never")
	if code != 2 || !strings.Contains(stderr, "backbone/tool/usage") {
		t.Fatalf("exit %d %s", code, stderr)
	}
	_, stderr, code = run(t, dir, nil, "check", "--severity", "backbone/kernel-fault=off")
	if code != 2 || !strings.Contains(stderr, "cannot set") {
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

func run(t *testing.T, dir string, env []string, args ...string) (string, string, int) {
	t.Helper()
	if env == nil {
		env = []string{}
	}
	var stdout, stderr bytes.Buffer
	full := append([]string{}, args...)
	if dir != "" {
		full = append(full, "--root", dir)
	}
	code := Main(full, &stdout, &stderr, env, func() (string, error) { return dir, nil })
	return stdout.String(), stderr.String(), code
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
