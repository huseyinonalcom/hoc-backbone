// Package harness is the §24 conformance suite. Implemented kernel
// fixtures run the built kernel and compare canonical artifacts
// against expected/ goldens (plus schema validation); adapter
// fixtures replay requests through the bridge and compare NDJSON
// records. Run with -update to (re)record goldens.
package harness

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/huseyinonalcom/hoc-backbone/internal/canon"
)

var updateGoldens = flag.Bool("update", false, "rewrite expected/ goldens from actual output")

// platformPkgRx matches the @typescript platform-package segment
// (typescript-win32-x64, typescript-darwin-arm64, ...); adapter
// records embed host-absolute paths under it, so goldens scrub the
// host prefix and platform segment to stay machine-independent.
var platformPkgRx = regexp.MustCompile(`typescript-(win32|darwin|linux)-(x64|arm64)/`)

var (
	backboneExe   string
	bridgeExe     string
	tsStaged      bool
	dartStaged    bool
	runtimeStaged bool
	runtimeNode   string
	validator     *schemaValidator
)

// TestMain builds the kernel and stages the bridge plus the Go
// adapter payload once; implemented fixtures run the built kernel
// as a subprocess, with the bridge locatable through the
// environment (§6.4).
func TestMain(m *testing.M) {
	root, err := moduleRootAbs()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	tmpRoot := filepath.Join(root, ".gotmp")
	if err := os.MkdirAll(tmpRoot, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	dir, err := os.MkdirTemp(tmpRoot, "backbone-harness-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer os.RemoveAll(dir)
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	backboneExe = filepath.Join(dir, "backbone"+ext)
	payloadDir := filepath.Join(dir, "adapters", "go")
	if err := os.MkdirAll(payloadDir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	adapterExePath := filepath.Join(payloadDir, "backbone-adapter-go"+ext)
	bridgeExe = filepath.Join(dir, "adapter-bridge"+ext)
	build := func(out, pkg, workdir string) error {
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", out, pkg)
		cmd.Dir = workdir
		if o, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("build %s: %w\n%s", pkg, err, o)
		}
		return nil
	}
	if err := build(backboneExe, "./cmd/backbone", root); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := build(adapterExePath, "./cmd/backbone-adapter-go", filepath.Join(root, "adapters", "go")); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := build(bridgeExe, "./cmd/adapter-bridge", filepath.Join(root, "adapter-bridge")); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	// Stage the TS adapter payload (dist/cli.js via node) when node
	// and npm are available; TS fixtures skip otherwise.
	tsStaged = stageTSAdapter(root, dir)
	dartStaged = stageDartAdapter(root, dir)
	runtimeStaged, runtimeNode = stageRuntime(root, dir)
	// Load the generated schemas for artifact validation (§24).
	validator = &schemaValidator{roots: map[string]any{}}
	schemaFiles := []string{
		"adapter-protocol.schema.json", "config.schema.json", "crash.schema.json",
		"evaluation.schema.json", "graph.schema.json", "ir.schema.json",
	}
	for _, name := range schemaFiles {
		b, err := os.ReadFile(filepath.Join(root, "schema", name))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		var doc any
		if err := json.Unmarshal(b, &doc); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		validator.roots[name] = doc
	}
	os.Exit(m.Run())
}

// stageTSAdapter copies adapters/ts into the staging adapters/ layout
// and builds it there. Returns false when node/npm are unavailable.
func stageTSAdapter(root, stage string) bool {
	if _, err := exec.LookPath("node"); err != nil {
		return false
	}
	if _, err := exec.LookPath("npm"); err != nil {
		return false
	}
	src := filepath.Join(root, "adapters", "ts")
	dest := filepath.Join(stage, "adapters", "ts")
	for _, name := range []string{"package.json", "tsconfig.json", "src", "node_modules"} {
		if err := copyPath(filepath.Join(src, name), filepath.Join(dest, name)); err != nil {
			fmt.Fprintf(os.Stderr, "ts staging copy %s: %v\n", name, err)
			return false
		}
	}
	// The build script regenerates protocol types via
	// ../../scripts/gen-adapter-protocol.mjs, which resolves the repo
	// root from its own path and writes under <root>/adapters/.... Stage
	// scripts/ + schema/ at the stage root and pre-create the output
	// dirs so generation succeeds (its TS output lands outside the
	// compiled tree; the copied committed protocol.ts is fresh).
	if err := copyPath(filepath.Join(root, "scripts"), filepath.Join(stage, "scripts")); err != nil {
		fmt.Fprintf(os.Stderr, "ts staging copy scripts: %v\n", err)
		return false
	}
	if err := copyPath(filepath.Join(root, "schema"), filepath.Join(stage, "schema")); err != nil {
		fmt.Fprintf(os.Stderr, "ts staging copy schema: %v\n", err)
		return false
	}
	for _, d := range []string{
		filepath.Join(stage, "adapters", "ts", "src"),
		filepath.Join(stage, "adapters", "dart", "lib"),
		filepath.Join(stage, "adapters", "go", "internal", "protocol"),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			fmt.Fprintf(os.Stderr, "ts staging mkdir %s: %v\n", d, err)
			return false
		}
	}
	cmd := exec.Command("npm", "run", "build")
	cmd.Dir = dest
	cmd.Env = append(os.Environ(), "npm_config_cache="+filepath.Join(stage, ".npm-cache"))
	if o, err := cmd.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "ts staging build: %v\n%s\n", err, o)
		return false
	}
	return true
}

// stageDartAdapter copies adapters/dart (source-run payload) into
// the staging adapters/ layout. Returns false when dart is unavailable.
func stageDartAdapter(root, stage string) bool {
	if _, err := exec.LookPath("dart"); err != nil {
		return false
	}
	dest := filepath.Join(stage, "adapters", "dart")
	if err := copyPath(filepath.Join(root, "adapters", "dart"), dest); err != nil {
		fmt.Fprintf(os.Stderr, "dart staging copy: %v\n", err)
		return false
	}
	// A fresh checkout has no .dart_tool/package_config.json, so the
	// copied payload cannot resolve its own package until pub get runs.
	pub := exec.Command("dart", "pub", "get")
	pub.Dir = dest
	if o, err := pub.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "dart staging pub get: %v\n%s\n", err, o)
		return false
	}
	return true
}

// stageRuntime copies the runtime package into staging, builds it
// (tsc resolves from the repo root node_modules), and writes the
// scenario runner script. Returns false when node/npm/the build is
// unavailable; runtime areas then skip.
func stageRuntime(root, stage string) (bool, string) {
	if _, err := exec.LookPath("node"); err != nil {
		return false, ""
	}
	dest := filepath.Join(stage, "runtime")
	for _, name := range []string{"package.json", "tsconfig.json", "src"} {
		if err := copyPath(filepath.Join(root, "runtime", name), filepath.Join(dest, name)); err != nil {
			fmt.Fprintf(os.Stderr, "runtime staging copy %s: %v\n", name, err)
			return false, ""
		}
	}
	build := exec.Command("npm", "run", "build")
	build.Dir = dest
	build.Env = childEnv()
	var bout bytes.Buffer
	build.Stderr = &bout
	build.Stdout = &bout
	if err := build.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "runtime staging build: %v\n%s\n", err, bout.String())
		return false, ""
	}
	runner := filepath.Join(dest, "scenario-runner.mjs")
	script := "import { readFileSync } from \"node:fs\";\n" +
		"import { printScenario } from \"./dist/src/harness.js\";\n" +
		"const scenario = JSON.parse(readFileSync(process.argv[2], \"utf8\"));\n" +
		"process.stdout.write(await printScenario(scenario) + \"\\n\");\n"
	if err := os.WriteFile(runner, []byte(script), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "runtime runner write: %v\n", err)
		return false, ""
	}
	return true, runner
}

func copyPath(src, dest string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dest, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
}

func moduleRootAbs() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return filepath.Clean(filepath.Join(wd, "..", "..")), nil
}

type manifest struct {
	Areas []area `json:"areas"`
}

type area struct {
	ID      string   `json:"id"`
	Dir     string   `json:"dir"`
	Profile string   `json:"profile"`
	Spec    string   `json:"spec"`
	Status  string   `json:"status"`
	Command []string `json:"command"`
	Files   []string `json:"files"`
	// Requires names an optional staged payload ("ts"); the area
	// skips when it is unavailable.
	Requires   string   `json:"requires,omitempty"`
	WarmDelete []string `json:"warmDelete,omitempty"`
	Expect     struct {
		ExitCode             int      `json:"exitCode"`
		Stdout               string   `json:"stdout"`
		StdoutEqualsArtifact string   `json:"stdoutEqualsArtifact,omitempty"`
		StderrContains       string   `json:"stderrContains,omitempty"`
		Note                 bool     `json:"note,omitempty"`
		Warm                 bool     `json:"warm,omitempty"`
		Absent               []string `json:"absent,omitempty"`
		Artifacts            []struct {
			Path   string `json:"path"`
			Golden string `json:"golden"`
		} `json:"artifacts,omitempty"`
	} `json:"expect"`
}

func TestManifest(t *testing.T) {
	root := moduleRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "conformance", "fixtures", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var man manifest
	if err := json.Unmarshal(raw, &man); err != nil {
		t.Fatal(err)
	}
	if len(man.Areas) == 0 {
		t.Fatal("manifest has no areas")
	}
	seen := map[string]bool{}
	for _, a := range man.Areas {
		if a.ID == "" || a.Dir == "" || a.Status == "" {
			t.Fatalf("incomplete area %+v", a)
		}
		if seen[a.ID] {
			t.Fatalf("duplicate area %s", a.ID)
		}
		seen[a.ID] = true
		dir := filepath.Join(root, "conformance", "fixtures", a.Dir)
		for _, name := range a.Files {
			if _, err := os.Stat(filepath.Join(root, name)); err != nil {
				t.Errorf("%s missing %s", a.ID, name)
			}
		}
		if a.Status == "implemented" {
			t.Run(a.ID, func(t *testing.T) { runImplemented(t, dir, a) })
		} else if a.Status == "implemented-adapter" {
			t.Run(a.ID, func(t *testing.T) { runAdapterFixture(t, dir, a) })
		} else if a.Status == "implemented-emit" {
			t.Run(a.ID, func(t *testing.T) { runEmitIndependence(t, dir, a) })
		} else if a.Status == "implemented-lsp" {
			t.Run(a.ID, func(t *testing.T) { runLSPFixture(t, dir, a) })
		} else if a.Status == "implemented-runtime" {
			t.Run(a.ID, func(t *testing.T) { runRuntimeFixture(t, dir, a) })
		}
	}
	if !seen["empty-config"] || !seen["helper-collapse"] || !seen["no-rules-no-results"] {
		t.Fatal("required §24 areas missing from the manifest")
	}
}

// runKernel executes the built kernel in dest and returns
// (exit code, stdout, stderr).
func runKernel(t *testing.T, dest string, command []string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	args := append(append([]string{}, command...), "--root", dest)
	cmd := exec.Command(backboneExe, args...)
	cmd.Dir = dest
	cmd.Env = childEnv()
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	code := 0
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			t.Fatalf("run backbone: %v", err)
		}
		code = ee.ExitCode()
	}
	return code, stdout.String(), stderr.String()
}

func runImplemented(t *testing.T, src string, a area) {
	t.Helper()
	if a.Requires == "ts" && !tsStaged {
		t.Skip("TS adapter payload not staged (node/npm unavailable)")
	}
	if a.Requires == "dart" && !dartStaged {
		t.Skip("Dart adapter payload not staged (dart unavailable)")
	}
	if a.Expect.Warm {
		runWarmProperty(t, src, a)
		return
	}
	dest := t.TempDir()
	if err := copyTree(src, dest); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := runKernel(t, dest, a.Command)
	if code != a.Expect.ExitCode {
		t.Fatalf("exit %d stderr %s", code, stderr)
	}
	if a.Expect.StdoutEqualsArtifact != "" {
		art, err := os.ReadFile(filepath.Join(dest, filepath.FromSlash(a.Expect.StdoutEqualsArtifact)))
		if err != nil {
			t.Fatal(err)
		}
		if stdout != string(art) {
			t.Fatalf("stdout differs from %s", a.Expect.StdoutEqualsArtifact)
		}
	} else if stdout != a.Expect.Stdout {
		t.Fatalf("stdout %q", stdout)
	}
	if a.Expect.StderrContains != "" {
		if !strings.Contains(stderr, a.Expect.StderrContains) {
			t.Fatalf("stderr %q must contain %q", stderr, a.Expect.StderrContains)
		}
	} else if stderr != "" {
		t.Fatalf("stderr %s", stderr)
	}
	if a.Expect.Note {
		if _, err := os.Stat(filepath.Join(dest, ".backbone", "NOTE.md")); err != nil {
			t.Fatal("empty configuration should write NOTE.md")
		}
	}
	for _, absent := range a.Expect.Absent {
		if _, err := os.Stat(filepath.Join(dest, filepath.FromSlash(absent))); !os.IsNotExist(err) {
			t.Errorf("%s must be absent (err %v)", absent, err)
		}
	}
	for _, art := range a.Expect.Artifacts {
		raw, err := os.ReadFile(filepath.Join(dest, filepath.FromSlash(art.Path)))
		if err != nil {
			t.Fatalf("artifact %s: %v", art.Path, err)
		}
		validateArtifact(t, art.Path, raw)
		compareGolden(t, src, raw, art.Path, art.Golden)
	}
}

// runWarmProperty (§24/§23): prime the cache on destA, apply the
// warm/ overlay and deletions, re-run; the artifacts must equal a
// cold run on the same final tree in destB.
func runWarmProperty(t *testing.T, src string, a area) {
	t.Helper()
	paths := []string{}
	for _, art := range a.Expect.Artifacts {
		paths = append(paths, art.Path)
	}
	readAll := func(dest string) map[string][]byte {
		out := map[string][]byte{}
		for _, p := range paths {
			b, err := os.ReadFile(filepath.Join(dest, filepath.FromSlash(p)))
			if err != nil {
				t.Fatalf("warm artifact %s: %v", p, err)
			}
			out[p] = normalizeArtifact(t, p, b)
		}
		return out
	}
	applyWarm := func(dest string) {
		warmDir := filepath.Join(src, "warm")
		if _, err := os.Stat(warmDir); err == nil {
			if err := copyTree(warmDir, dest); err != nil {
				t.Fatal(err)
			}
		}
		for _, rel := range a.WarmDelete {
			if err := os.RemoveAll(filepath.Join(dest, filepath.FromSlash(rel))); err != nil {
				t.Fatal(err)
			}
		}
	}

	destA := t.TempDir()
	if err := copyTree(src, destA); err != nil {
		t.Fatal(err)
	}
	codePrime, _, _ := runKernel(t, destA, a.Command)
	if codePrime != a.Expect.ExitCode {
		t.Fatalf("priming run exit %d, want %d", codePrime, a.Expect.ExitCode)
	}
	applyWarm(destA)
	codeWarm, _, _ := runKernel(t, destA, a.Command)
	if codeWarm != a.Expect.ExitCode {
		t.Fatalf("warm run exit %d, want %d", codeWarm, a.Expect.ExitCode)
	}
	warmArts := readAll(destA)

	destB := t.TempDir()
	if err := copyTree(src, destB); err != nil {
		t.Fatal(err)
	}
	applyWarm(destB)
	codeCold, _, _ := runKernel(t, destB, a.Command)
	if codeCold != a.Expect.ExitCode {
		t.Fatalf("cold run exit %d, want %d", codeCold, a.Expect.ExitCode)
	}
	coldArts := readAll(destB)
	for _, p := range paths {
		if !bytes.Equal(warmArts[p], coldArts[p]) {
			t.Errorf("warm artifact %s differs from cold:\nwarm: %s\ncold: %s", p, warmArts[p], coldArts[p])
		}
	}
}

// replayHarvest substitutes the request's __REPO_ROOT__ placeholder
// with dest, runs one bridge harvest for the request's language, and
// returns the raw NDJSON stdout.
func replayHarvest(t *testing.T, dest string, reqRaw []byte) []byte {
	t.Helper()
	reqBody := bytes.ReplaceAll(reqRaw, []byte("__REPO_ROOT__"), []byte(filepath.ToSlash(dest)))
	lang := "ts"
	var reqDoc map[string]any
	if err := json.Unmarshal(reqBody, &reqDoc); err == nil {
		if s, ok := reqDoc["language"].(string); ok && s != "" {
			lang = s
		}
	}
	// Bounded replay: a wedged payload (e.g. dart under a write-
	// restricted sandbox, where its caches are unwritable) must fail
	// fast with both streams shown, not hang the suite.
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bridgeExe, lang, "harvest")
	cmd.Dir = dest
	cmd.Env = childEnv()
	cmd.Stdin = bytes.NewReader(reqBody)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("bridge harvest (%s): %v\nstderr: %s\nstdout: %s", lang, err, stderr.String(), stdout.String())
	}
	return stdout.Bytes()
}

// scrubAdapterPaths removes host-absolute prefixes (fixture temp
// dir, repo root) and the @typescript platform-package segment
// from adapter records so goldens are machine-independent.
func scrubAdapterPaths(t *testing.T, dest string, b []byte) []byte {
	t.Helper()
	root, err := moduleRootAbs()
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, p := range []string{filepath.ToSlash(dest) + "/", filepath.ToSlash(root) + "/"} {
		s = strings.ReplaceAll(s, p, "")
	}
	return []byte(platformPkgRx.ReplaceAllLiteralString(s, "typescript-<platform>/"))
}

// runAdapterFixture replays a recorded harvest request through the
// bridge and compares the NDJSON record sequence (§24 adapter layer).
func runAdapterFixture(t *testing.T, src string, a area) {
	t.Helper()
	if a.Requires == "ts" && !tsStaged {
		t.Skip("TS adapter payload not staged (node/npm unavailable)")
	}
	if a.Requires == "dart" && !dartStaged {
		t.Skip("Dart adapter payload not staged (dart unavailable)")
	}
	dest := t.TempDir()
	if err := copyTree(src, dest); err != nil {
		t.Fatal(err)
	}
	reqRaw, err := os.ReadFile(filepath.Join(src, "request.json"))
	if err != nil {
		t.Fatal(err)
	}
	actual := normalizeNDJSON(t, replayHarvest(t, dest, reqRaw))
	actual = scrubAdapterPaths(t, dest, actual)
	goldenPath := filepath.Join(src, "expected.ndjson")
	if *updateGoldens {
		if err := os.WriteFile(goldenPath, actual, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	golden, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(actual, golden) {
		t.Fatalf("adapter records differ from golden:\nactual:\n%s\ngolden:\n%s", actual, golden)
	}
}

// runEmitIndependence (§6.5): every record emitted for a file must
// be identical whether the file is emitted alone or with all of
// scope. Replays request-all.json and request-subset.json over the
// same tree and compares per-record canonical bytes.
func runEmitIndependence(t *testing.T, src string, a area) {
	t.Helper()
	if a.Requires == "ts" && !tsStaged {
		t.Skip("TS adapter payload not staged (node/npm unavailable)")
	}
	if a.Requires == "dart" && !dartStaged {
		t.Skip("Dart adapter payload not staged (dart unavailable)")
	}
	dest := t.TempDir()
	if err := copyTree(src, dest); err != nil {
		t.Fatal(err)
	}
	keyed := func(name string) map[string]string {
		raw, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			t.Fatal(err)
		}
		nd := replayHarvest(t, dest, raw)
		out := map[string]string{}
		for _, line := range strings.Split(strings.TrimRight(string(nd), "\n"), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			var v map[string]any
			if err := json.Unmarshal([]byte(line), &v); err != nil {
				t.Fatalf("record is not JSON: %v (%s)", err, line)
			}
			kind, _ := v["record"].(string)
			if kind == "end" {
				continue // file counts legitimately differ between emit modes
			}
			p, _ := v["path"].(string)
			if p == "" {
				p, _ = v["id"].(string)
			}
			cb, err := canon.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			out[kind+"|"+p] = string(cb)
		}
		return out
	}
	all := keyed("request-all.json")
	subset := keyed("request-subset.json")
	if len(subset) == 0 {
		t.Fatal("subset replay emitted no records")
	}
	sawFile := false
	for k, want := range subset {
		if strings.HasPrefix(k, "file|") {
			sawFile = true
		}
		got, ok := all[k]
		if !ok {
			t.Errorf("subset record %s absent from all-emit run", k)
			continue
		}
		if got != want {
			t.Errorf("record %s differs between emit modes:\nall:    %s\nsubset: %s", k, got, want)
		}
	}
	if !sawFile {
		t.Error("subset replay emitted no file record")
	}
}

// runLSPFixture drives a scripted LSP stdio session (§24 lsp
// profile) against the built kernel and compares the canonical
// message sequence. script.json steps: {"send": template},
// {"waitContains": substring}, {"shutdown": true}. Templates use
// __ROOT_URI__, __DOC_URI__ (src/a.go), __DOC_TEXT_JSON__.
func runLSPFixture(t *testing.T, src string, a area) {
	t.Helper()
	dest := t.TempDir()
	if err := copyTree(src, dest); err != nil {
		t.Fatal(err)
	}
	scriptRaw, err := os.ReadFile(filepath.Join(src, "script.json"))
	if err != nil {
		t.Fatal(err)
	}
	var script struct {
		Steps []struct {
			Send         string `json:"send"`
			WaitContains string `json:"waitContains"`
			Shutdown     bool   `json:"shutdown"`
		} `json:"steps"`
	}
	if err := json.Unmarshal(scriptRaw, &script); err != nil {
		t.Fatal(err)
	}
	docText, err := os.ReadFile(filepath.Join(src, "src", "a.go"))
	if err != nil {
		t.Fatal(err)
	}
	docJSON, _ := json.Marshal(string(docText))
	subst := func(s string) string {
		s = strings.ReplaceAll(s, "__ROOT_URI__", "file:///"+filepath.ToSlash(dest))
		s = strings.ReplaceAll(s, "__DOC_URI__", "file:///"+filepath.ToSlash(filepath.Join(dest, "src", "a.go")))
		s = strings.ReplaceAll(s, "__DOC_TEXT_JSON__", string(docJSON))
		return s
	}

	cmd := exec.Command(backboneExe, "lsp", "--root", dest)
	cmd.Dir = dest
	cmd.Env = childEnv()
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var bodies [][]byte
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		r := bufio.NewReader(stdout)
		for {
			body, rerr := readLSPFrame(r)
			if rerr != nil {
				return
			}
			mu.Lock()
			bodies = append(bodies, body)
			mu.Unlock()
		}
	}()
	joined := func() string {
		mu.Lock()
		defer mu.Unlock()
		var sb strings.Builder
		for _, b := range bodies {
			sb.Write(b)
			sb.WriteByte('\n')
		}
		return sb.String()
	}
	exitCode := make(chan int, 1)
	go func() {
		err := cmd.Wait()
		code := 0
		if err != nil {
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				code = ee.ExitCode()
			} else {
				code = -1
			}
		}
		exitCode <- code
	}()
	writeFrame := func(body string) {
		fmt.Fprintf(stdin, "Content-Length: %d\r\n\r\n%s", len(body), body)
	}
	for _, step := range script.Steps {
		switch {
		case step.Send != "":
			writeFrame(subst(step.Send))
		case step.WaitContains != "":
			want := subst(step.WaitContains)
			deadline := time.Now().Add(120 * time.Second)
			for !strings.Contains(joined(), want) && time.Now().Before(deadline) {
				time.Sleep(50 * time.Millisecond)
			}
			if !strings.Contains(joined(), want) {
				t.Fatalf("LSP output never contained %q\nstderr: %s\noutput:\n%s", want, stderr.String(), joined())
			}
		case step.Shutdown:
			writeFrame(`{"jsonrpc":"2.0","id":99,"method":"shutdown","params":null}`)
			writeFrame(`{"jsonrpc":"2.0","method":"exit"}`)
		}
	}
	_ = stdin.Close()
	select {
	case code := <-exitCode:
		if code != a.Expect.ExitCode {
			t.Fatalf("lsp exit %d, want %d (stderr: %s)", code, a.Expect.ExitCode, stderr.String())
		}
	case <-time.After(120 * time.Second):
		t.Fatalf("lsp server did not exit\nstderr: %s\noutput:\n%s", stderr.String(), joined())
	}
	<-readerDone

	mu.Lock()
	defer mu.Unlock()
	var out bytes.Buffer
	destSlash := filepath.ToSlash(dest)
	for _, b := range bodies {
		// URIs embed the random temp root; normalize to a
		// placeholder so goldens are portable.
		b = bytes.ReplaceAll(b, []byte("file:///"+destSlash), []byte("__ROOT_URI__"))
		b = bytes.ReplaceAll(b, []byte(destSlash), []byte("__ROOT__"))
		var v any
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatalf("message is not JSON: %v (%s)", err, b)
		}
		stripLSPVolatile(v)
		// Transient empty publishes (before the first full run
		// lands) are timing-dependent; skip them.
		if m, ok := v.(map[string]any); ok && m["method"] == "textDocument/publishDiagnostics" {
			if p, ok := m["params"].(map[string]any); ok {
				if ds, ok := p["diagnostics"].([]any); ok && len(ds) == 0 {
					continue
				}
			}
		}
		cb, err := canon.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		out.Write(cb)
		out.WriteByte('\n')
	}
	goldenPath := filepath.Join(src, "expected.ndjson")
	if *updateGoldens {
		if err := os.WriteFile(goldenPath, out.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	golden, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), golden) {
		t.Fatalf("LSP messages differ from golden:\nactual:\n%s\ngolden:\n%s", out.Bytes(), golden)
	}
}

func readLSPFrame(r *bufio.Reader) ([]byte, error) {
	length := -1
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimSpace(line)
		if line == "" {
			break
		}
		if strings.HasPrefix(strings.ToLower(line), "content-length:") {
			n, err := strconv.Atoi(strings.TrimSpace(line[len("content-length:"):]))
			if err != nil {
				return nil, err
			}
			length = n
		}
	}
	if length < 0 {
		return nil, fmt.Errorf("missing Content-Length")
	}
	body := make([]byte, length)
	_, err := io.ReadFull(r, body)
	return body, err
}

// stripLSPVolatile zeroes irStatus fields that vary per run.
func stripLSPVolatile(v any) {
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	params, ok := m["params"].(map[string]any)
	if !ok {
		return
	}
	for _, k := range []string{"runId", "ageMs", "finishedAt"} {
		if _, has := params[k]; has {
			params[k] = 0
			if k == "runId" {
				params[k] = ""
			}
		}
	}
}

// runRuntimeFixture executes an RT6 scenario through the staged
// runtime's printScenario and compares the canonical payload to
// expected.json (§24 runtime profile).
func runRuntimeFixture(t *testing.T, src string, a area) {
	t.Helper()
	if !runtimeStaged {
		t.Skip("runtime payload not staged (node/npm/tsc unavailable)")
	}
	scenarioPath := filepath.Join(src, "scenario.json")
	cmd := exec.Command("node", runtimeNode, scenarioPath)
	cmd.Env = childEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("runtime scenario: %v\nstderr: %s", err, stderr.String())
	}
	actual := bytes.TrimRight(stdout.Bytes(), "\n")
	goldenPath := filepath.Join(src, "expected.json")
	if *updateGoldens {
		if err := os.WriteFile(goldenPath, append(actual, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	golden, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(actual, bytes.TrimRight(golden, "\n")) {
		t.Fatalf("runtime payload differs from golden:\nactual: %s\ngolden: %s", actual, bytes.TrimRight(golden, "\n"))
	}
}

// normalizeNDJSON canonicalizes each NDJSON record line as JSON.
func normalizeNDJSON(t *testing.T, b []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	for _, line := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var v any
		if err := json.Unmarshal([]byte(line), &v); err != nil {
			t.Fatalf("record is not JSON: %v (%s)", err, line)
		}
		cb, err := canon.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		out.Write(cb)
		out.WriteByte('\n')
	}
	return out.Bytes()
}

// normalizeArtifact returns the comparison form of an artifact:
// JSON artifacts are parsed, stripped of volatile fields (runId,
// toolchain version), and canonically marshaled; other files are
// byte-exact.
func normalizeArtifact(t *testing.T, path string, raw []byte) []byte {
	t.Helper()
	if !strings.HasSuffix(path, ".json") {
		return raw
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("%s is not JSON: %v", path, err)
	}
	stripVolatile(v)
	b, err := canon.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func stripVolatile(v any) {
	switch c := v.(type) {
	case map[string]any:
		for k, val := range c {
			if k == "runId" {
				c[k] = ""
				continue
			}
			if k == "adapters" {
				if ads, ok := val.([]any); ok {
					for _, a := range ads {
						if m, ok := a.(map[string]any); ok {
							if tc, ok := m["toolchain"].(map[string]any); ok {
								tc["version"] = ""
							}
						}
					}
				}
				continue
			}
			stripVolatile(val)
		}
	case []any:
		for _, el := range c {
			stripVolatile(el)
		}
	}
}

func schemaForArtifact(path string) string {
	base := filepath.Base(path)
	switch base {
	case "ir.json":
		return "ir.schema.json"
	case "evaluation.json":
		return "evaluation.schema.json"
	case "graph.json":
		return "graph.schema.json"
	}
	if strings.Contains(filepath.ToSlash(path), "crash/") {
		return "crash.schema.json"
	}
	return ""
}

func validateArtifact(t *testing.T, path string, raw []byte) {
	t.Helper()
	doc := schemaForArtifact(path)
	if doc == "" || validator == nil {
		return
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return // reported by compareGolden
	}
	if errs := validator.validate(doc, v); len(errs) > 0 {
		t.Errorf("artifact %s fails %s:\n%s", path, doc, strings.Join(errs, "\n"))
	}
}

func compareGolden(t *testing.T, src string, raw []byte, artPath, goldenRel string) {
	t.Helper()
	actual := normalizeArtifact(t, artPath, raw)
	goldenPath := filepath.Join(src, filepath.FromSlash(goldenRel))
	if *updateGoldens {
		if err := os.MkdirAll(filepath.Dir(goldenPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(goldenPath, actual, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	golden, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("golden %s: %v (run with -update)", goldenRel, err)
	}
	if !bytes.Equal(actual, golden) {
		t.Fatalf("artifact %s differs from golden %s:\nactual:\n%s\ngolden:\n%s", artPath, goldenRel, actual, golden)
	}
}

func copyTree(src, dest string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		base := filepath.Base(rel)
		if base == "fixture.json" || base == "expected" || base == "warm" {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		target := filepath.Join(dest, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	root, err := moduleRootAbs()
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// childEnv is the fixture subprocess environment: the inherited
// environment minus CI (so housekeeping runs, §3.5), plus the
// locatable adapter bridge (§6.4).
func childEnv() []string {
	env := []string{}
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "CI=") {
			continue
		}
		env = append(env, kv)
	}
	return append(env, "BACKBONE_ADAPTER_BRIDGE="+bridgeExe)
}
