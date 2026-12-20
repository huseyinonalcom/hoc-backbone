package lsp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
	"github.com/huseyinonalcom/hoc-backbone/internal/pipeline/lsprun"
)

// syncBuffer is a goroutine-safe bytes.Buffer for server output
// polled by the test while Serve writes.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func frame(body string) string {
	return fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body)
}

func TestServePublishesDiagnostics(t *testing.T) {
	dir := t.TempDir()
	src := "package src\n\ntype In struct{ ID string }\ntype Thing struct{ ID string }\n\nfunc MakeThing(in In) *Thing { return &Thing{ID: in.ID} }\n\nvar X = MakeThing(In{ID: \"x\"})\n"
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/fix\n\ngo 1.23\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "a.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := "export default {\n" +
		"  version: 1,\n" +
		"  nodeTypes: { Thing: { type: \"*Thing\" } },\n" +
		"  directories: [{ id: \"src\", path: \"src/**\", canNotContain: [] }],\n" +
		"  rules: [\n" +
		"    { id: \"no-thing\", on: \"node\", subject: \"Thing\",\n" +
		"      condition: { where: { operand: \"node.type\", op: \"equals\", value: \"Thing\" } },\n" +
		"      result: { message: \"thing found\" } },\n" +
		"  ],\n" +
		"};\n"
	if err := os.WriteFile(filepath.Join(dir, "backbone.config.mts"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	uri := "file:///" + filepath.ToSlash(filepath.Join(dir, "src", "a.go"))
	inR, inW := io.Pipe()
	var out syncBuffer
	done := make(chan int, 1)
	go func() {
		done <- Serve(dir, true, true, nil, inR, &out)
	}()
	go func() {
		msgs := []string{
			`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"rootUri":"file:///` + filepath.ToSlash(dir) + `"}}`,
			`{"jsonrpc":"2.0","method":"initialized","params":{}}`,
			`{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":{"uri":"` + uri + `","languageId":"go","version":1,"text":` + jsonString(src) + `}}}`,
		}
		for _, m := range msgs {
			_, _ = io.WriteString(inW, frame(m))
		}
		// Wait for the published rule diagnostic instead of a fixed
		// sleep: under full-suite load the harvest can exceed any
		// short fixed budget.
		deadline := time.Now().Add(60 * time.Second)
		for !strings.Contains(out.String(), "thing found") && time.Now().Before(deadline) {
			time.Sleep(50 * time.Millisecond)
		}
		_, _ = io.WriteString(inW, frame(`{"jsonrpc":"2.0","id":2,"method":"shutdown","params":null}`))
		_, _ = io.WriteString(inW, frame(`{"jsonrpc":"2.0","method":"exit"}`))
		_ = inW.Close()
	}()

	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("exit code %d", code)
		}
	case <-time.After(90 * time.Second):
		t.Fatal("server did not exit")
	}

	raw := out.String()
	if !strings.Contains(raw, `"textDocumentSync"`) {
		t.Fatalf("no initialize capabilities in:\n%s", raw)
	}
	if !strings.Contains(raw, "backbone/irStatus") {
		t.Fatalf("no irStatus notification in:\n%s", raw)
	}
	if !strings.Contains(raw, "thing found") {
		t.Fatalf("no rule diagnostic in:\n%s", raw)
	}
	if !strings.Contains(raw, `"code":"no-thing"`) {
		t.Fatalf("diagnostic code missing in:\n%s", raw)
	}
}

// TestServeEmptyConfigStaysAlive: with the empty template config the
// server answers initialize and shutdown instead of exiting,
// so clients never write to a dead process.
func TestServeEmptyConfigStaysAlive(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "backbone.config.mts"), []byte("export default {};\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var in bytes.Buffer
	in.WriteString(frame(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`))
	in.WriteString(frame(`{"jsonrpc":"2.0","method":"initialized","params":{}}`))
	in.WriteString(frame(`{"jsonrpc":"2.0","id":2,"method":"shutdown","params":null}`))
	in.WriteString(frame(`{"jsonrpc":"2.0","method":"exit"}`))
	var out bytes.Buffer
	if code := Serve(dir, true, true, nil, &in, &out); code != 0 {
		t.Fatalf("exit code %d; output %s", code, out.String())
	}
	if !strings.Contains(out.String(), `"id":2`) || !strings.Contains(out.String(), `"result":null`) {
		t.Fatalf("shutdown not answered: %s", out.String())
	}
}

// TestConvertColEncodings: code-point columns convert to
// utf-16 units (astral runes count 2) and utf-8 bytes.
func TestConvertColEncodings(t *testing.T) {
	lines := []string{"a😀bé"} // runes: a, 😀, b, é → cols 1..4
	cases := []struct {
		col  int
		enc  string
		want int
	}{
		{1, "utf-16", 0},
		{2, "utf-16", 1}, // before 😀
		{3, "utf-16", 3}, // before b: a(1) + 😀(2)
		{5, "utf-16", 5}, // end: a(1) + 😀(2) + b(1) + é(1)
		{3, "utf-8", 5},  // a(1) + 😀(4 bytes)
		{5, "utf-8", 8},  // a(1) + 😀(4) + b(1) + é(2)
	}
	for _, c := range cases {
		if got := convertCol(lines, 1, c.col, c.enc); got != c.want {
			t.Errorf("convertCol(col=%d, enc=%s) = %d, want %d", c.col, c.enc, got, c.want)
		}
	}
	// Beyond-buffer lines fall back to the code-point offset.
	if got := convertCol(lines, 9, 4, "utf-16"); got != 3 {
		t.Errorf("fallback = %d, want 3", got)
	}
	rng := &ir.Range{Start: ir.Pos{1, 3}, End: ir.Pos{1, 5}}
	pos := toLSPRange(rng, lines, "utf-16")
	if pos.Start.Line != 0 || pos.Start.Character != 3 || pos.End.Character != 5 {
		t.Errorf("toLSPRange = %+v, want start{0 3} end{0 5}", pos)
	}
}

// TestResultFileRangeBackboneID: a backbone-id-only result
// resolves its file and range from the last full IR's node.
func TestResultFileRangeBackboneID(t *testing.T) {
	out := &lsprun.FullOutput{Doc: &ir.IR{Nodes: []ir.Node{{
		BackboneID: "node:x",
		Type:       "Thing",
		File:       "src/a.go",
		Range:      ir.Range{Start: ir.Pos{3, 5}, End: ir.Pos{3, 9}},
	}}}}
	r := ir.Result{RuleID: "no-thing", BackboneID: "node:x"}
	file, rng := resultFileRange(out, r)
	if file != "src/a.go" {
		t.Fatalf("file = %q, want src/a.go", file)
	}
	if rng == nil || rng.Start[0] != 3 || rng.Start[1] != 5 {
		t.Fatalf("rng = %+v, want start [3 5]", rng)
	}
}

// serveFixture starts a server over a temp Go fixture and returns
// the pipe writer, the output buffer, and the done channel.
func serveFixture(t *testing.T, dir string) (io.WriteCloser, *syncBuffer, chan int) {
	t.Helper()
	inR, inW := io.Pipe()
	out := &syncBuffer{}
	done := make(chan int, 1)
	go func() { done <- Serve(dir, true, true, nil, inR, out) }()
	return inW, out, done
}

func waitForCount(t *testing.T, out *syncBuffer, want string, n int) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Count(out.String(), want) >= n {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("output never contained %q x%d (got %d):\n%s", want, n, strings.Count(out.String(), want), out.String())
}

func waitForOutput(t *testing.T, out *syncBuffer, want string) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(out.String(), want) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("output never contained %q:\n%s", want, out.String())
}

func shutdownServer(t *testing.T, inW io.WriteCloser, done chan int) {
	t.Helper()
	_, _ = io.WriteString(inW, frame(`{"jsonrpc":"2.0","id":99,"method":"shutdown","params":null}`))
	_, _ = io.WriteString(inW, frame(`{"jsonrpc":"2.0","method":"exit"}`))
	_ = inW.Close()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("exit code %d", code)
		}
	case <-time.After(90 * time.Second):
		t.Fatal("server did not exit")
	}
}

func goFixture(t *testing.T, message string) (dir, uri, cfgPath string) {
	t.Helper()
	dir = t.TempDir()
	src := "package src\n\ntype In struct{ ID string }\ntype Thing struct{ ID string }\n\nfunc MakeThing(in In) *Thing { return &Thing{ID: in.ID} }\n\nvar X = MakeThing(In{ID: \"x\"})\n"
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/fix\n\ngo 1.23\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "a.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cfgPath = filepath.Join(dir, "backbone.config.mts")
	cfg := "export default {\n" +
		"  version: 1,\n" +
		"  nodeTypes: { Thing: { type: \"*Thing\" } },\n" +
		"  directories: [{ id: \"src\", path: \"src/**\", canNotContain: [] }],\n" +
		"  rules: [\n" +
		"    { id: \"no-thing\", on: \"node\", subject: \"Thing\",\n" +
		"      condition: { where: { operand: \"node.type\", op: \"equals\", value: \"Thing\" } },\n" +
		"      result: { message: \"" + message + "\" } },\n" +
		"  ],\n" +
		"};\n"
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, "file:///" + filepath.ToSlash(filepath.Join(dir, "src", "a.go")), cfgPath
}

func fixtureSrc() string {
	return "package src\n\ntype In struct{ ID string }\ntype Thing struct{ ID string }\n\nfunc MakeThing(in In) *Thing { return &Thing{ID: in.ID} }\n\nvar X = MakeThing(In{ID: \"x\"})\n"
}

// Graph-wide results reach files that were never opened, and an
// external edit to such a file (a watched change) reruns the pipeline
// and clears the results it fixed.
func TestServePublishesClosedFiles(t *testing.T) {
	dir, _, _ := goFixture(t, "closed thing")
	abs := filepath.Join(dir, "src", "a.go")
	uri := pathToURI(abs)
	inW, out, done := serveFixture(t, dir)
	for _, m := range []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"rootUri":"` + pathToURI(dir) + `"}}`,
		`{"jsonrpc":"2.0","method":"initialized","params":{}}`,
	} {
		_, _ = io.WriteString(inW, frame(m))
	}
	waitForOutput(t, out, "closed thing")
	if !strings.Contains(out.String(), `"uri":"`+uri+`"`) {
		t.Fatalf("closed-file diagnostics not published under %s:\n%s", uri, out.String())
	}
	fixed := "package src\n\ntype In struct{ ID string }\ntype Thing struct{ ID string }\n\nfunc MakeThing(in In) *Thing { return &Thing{ID: in.ID} }\n"
	if err := os.WriteFile(abs, []byte(fixed), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(inW, frame(`{"jsonrpc":"2.0","method":"workspace/didChangeWatchedFiles","params":{"changes":[{"uri":"`+uri+`","type":2}]}}`))
	waitForOutput(t, out, `{"diagnostics":[],"uri":"`+uri+`"}`)
	shutdownServer(t, inW, done)
}

// TestServeWatchedConfigFile: a didChangeWatchedFiles for
// the config file triggers a debounced full run that picks up the
// new configuration.
func TestServeWatchedConfigFile(t *testing.T) {
	dir, uri, cfgPath := goFixture(t, "found one")
	inW, out, done := serveFixture(t, dir)
	defer func() { _ = inW.Close() }()
	init := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"rootUri":"file:///` + filepath.ToSlash(dir) + `","capabilities":{"general":{"positionEncodings":["utf-8","utf-16"]}}}}`
	for _, m := range []string{
		init,
		`{"jsonrpc":"2.0","method":"initialized","params":{}}`,
		`{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":{"uri":"` + uri + `","languageId":"go","version":1,"text":` + jsonString(fixtureSrc()) + `}}}`,
	} {
		_, _ = io.WriteString(inW, frame(m))
	}
	waitForOutput(t, out, "found one")
	if !strings.Contains(out.String(), `"positionEncoding":"utf-8"`) {
		t.Fatalf("utf-8 not negotiated:\n%s", out.String())
	}
	// Rewrite the config message and notify via watched files.
	_, uri2, cfg2 := goFixtureIn(t, dir, "found two")
	_ = uri2
	cfgPathSlash := filepath.ToSlash(cfgPath)
	if !strings.HasPrefix(cfgPathSlash, "/") {
		cfgPathSlash = "/" + cfgPathSlash
	}
	cfgURI := (&url.URL{Scheme: "file", Path: cfgPathSlash}).String()
	_ = cfg2
	_, _ = io.WriteString(inW, frame(`{"jsonrpc":"2.0","method":"workspace/didChangeWatchedFiles","params":{"changes":[{"uri":"`+cfgURI+`","type":2}]}}`))
	waitForOutput(t, out, "found two")
	shutdownServer(t, inW, done)
}

func goFixtureIn(t *testing.T, dir, message string) (string, string, string) {
	t.Helper()
	cfgPath := filepath.Join(dir, "backbone.config.mts")
	cfg := "export default {\n" +
		"  version: 1,\n" +
		"  nodeTypes: { Thing: { type: \"*Thing\" } },\n" +
		"  directories: [{ id: \"src\", path: \"src/**\", canNotContain: [] }],\n" +
		"  rules: [\n" +
		"    { id: \"no-thing\", on: \"node\", subject: \"Thing\",\n" +
		"      condition: { where: { operand: \"node.type\", op: \"equals\", value: \"Thing\" } },\n" +
		"      result: { message: \"" + message + "\" } },\n" +
		"  ],\n" +
		"};\n"
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, "", cfgPath
}

// TestPathKeyWindowsCase: on Windows, path equality for watched
// files must fold drive-letter case (clients send file:///g%3A/...
// while --root arrives as G:\...).
func TestPathKeyWindowsCase(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows path casing")
	}
	a := pathKey(`G:\GitHub\Repo\backbone.config.mts`)
	b := pathKey(`g:\github\repo\backbone.config.mts`)
	if a != b {
		t.Fatalf("pathKey case fold: %q != %q", a, b)
	}
	fromURI := pathKey(uriToPath("file:///g%3A/GitHub/Repo/backbone.config.mts"))
	if fromURI != a {
		t.Fatalf("uriToPath+pathKey: %q != %q", fromURI, a)
	}
}

// TestServeWatchedConfigFileVSCodeURI: same as
// TestServeWatchedConfigFile, but the watcher URI uses the VS Code
// form (lowercase drive, percent-encoded colon) against a server
// whose root came from an uppercase-drive fsPath. Regression test
// for config edits being ignored on Windows.
func TestServeWatchedConfigFileVSCodeURI(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows URI casing")
	}
	dir, uri, cfgPath := goFixture(t, "found one")
	inW, out, done := serveFixture(t, dir)
	defer func() { _ = inW.Close() }()
	init := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"rootUri":"file:///` + filepath.ToSlash(dir) + `","capabilities":{"general":{"positionEncodings":["utf-8","utf-16"]}}}}`
	for _, m := range []string{
		init,
		`{"jsonrpc":"2.0","method":"initialized","params":{}}`,
		`{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":{"uri":"` + uri + `","languageId":"go","version":1,"text":` + jsonString(fixtureSrc()) + `}}}`,
	} {
		_, _ = io.WriteString(inW, frame(m))
	}
	waitForOutput(t, out, "found one")
	goFixtureIn(t, dir, "found two")
	slashed := filepath.ToSlash(cfgPath)
	if len(slashed) >= 2 && slashed[1] == ':' {
		slashed = strings.ToLower(slashed[:1]) + "%3A" + slashed[2:]
	}
	cfgURI := "file:///" + slashed
	_, _ = io.WriteString(inW, frame(`{"jsonrpc":"2.0","method":"workspace/didChangeWatchedFiles","params":{"changes":[{"uri":"`+cfgURI+`","type":2}]}}`))
	waitForOutput(t, out, "found two")
	shutdownServer(t, inW, done)
}

// writeInvalidConfig replaces the fixture config with one whose
// directories entry sets two containment modes (invalid).
func writeInvalidConfig(t *testing.T, dir string) string {
	t.Helper()
	cfgPath := filepath.Join(dir, "backbone.config.mts")
	cfg := "export default {\n" +
		"  version: 1,\n" +
		"  nodeTypes: { Thing: { type: \"*Thing\" } },\n" +
		"  directories: [{ id: \"src\", path: \"src/**\", canNotContain: [], canContain: [\"languagePrimitives.go.type\"] }],\n" +
		"  rules: [],\n" +
		"};\n"
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	return cfgPath
}

// TestServeInvalidConfigDiag: a config edit that makes the config
// invalid publishes a diagnostic on the config file (instead of
// silence), and fixing the config clears it and resumes results.
func TestServeInvalidConfigDiag(t *testing.T) {
	dir, uri, cfgPath := goFixture(t, "found one")
	inW, out, done := serveFixture(t, dir)
	defer func() { _ = inW.Close() }()
	init := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"rootUri":"file:///` + filepath.ToSlash(dir) + `","capabilities":{"general":{"positionEncodings":["utf-8","utf-16"]}}}}`
	for _, m := range []string{
		init,
		`{"jsonrpc":"2.0","method":"initialized","params":{}}`,
		`{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":{"uri":"` + uri + `","languageId":"go","version":1,"text":` + jsonString(fixtureSrc()) + `}}}`,
	} {
		_, _ = io.WriteString(inW, frame(m))
	}
	waitForOutput(t, out, "found one")
	cfgPathSlash := filepath.ToSlash(cfgPath)
	if !strings.HasPrefix(cfgPathSlash, "/") {
		cfgPathSlash = "/" + cfgPathSlash
	}
	cfgURI := (&url.URL{Scheme: "file", Path: cfgPathSlash}).String()
	notifyWatched := func() {
		_, _ = io.WriteString(inW, frame(`{"jsonrpc":"2.0","method":"workspace/didChangeWatchedFiles","params":{"changes":[{"uri":"`+cfgURI+`","type":2}]}}`))
	}
	writeInvalidConfig(t, dir)
	notifyWatched()
	waitForOutput(t, out, `"code":"backbone/config/directories-mode-invalid"`)
	if !strings.Contains(out.String(), `"uri":"`+cfgURI+`"`) {
		t.Fatalf("config diagnostic not published on the config URI:\n%s", out.String())
	}
	// Fix the config: results resume and the config diagnostic clears.
	goFixtureIn(t, dir, "found two")
	notifyWatched()
	waitForOutput(t, out, "found two")
	waitForOutput(t, out, `"diagnostics":[],"uri":"`+cfgURI+`"`)
	shutdownServer(t, inW, done)
}

// TestServeInvalidConfigAtStartup: an invalid config present at
// startup still surfaces its diagnostic (held pending until
// `initialized`, then flushed).
func TestServeInvalidConfigAtStartup(t *testing.T) {
	dir, uri, _ := goFixture(t, "found one")
	writeInvalidConfig(t, dir)
	inW, out, done := serveFixture(t, dir)
	defer func() { _ = inW.Close() }()
	init := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"rootUri":"file:///` + filepath.ToSlash(dir) + `","capabilities":{}}}`
	for _, m := range []string{
		init,
		`{"jsonrpc":"2.0","method":"initialized","params":{}}`,
		`{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":{"uri":"` + uri + `","languageId":"go","version":1,"text":` + jsonString(fixtureSrc()) + `}}}`,
	} {
		_, _ = io.WriteString(inW, frame(m))
	}
	waitForOutput(t, out, `"code":"backbone/config/directories-mode-invalid"`)
	shutdownServer(t, inW, done)
}

// TestServeInvalidConfigMultipleDiags: a config with several
// problems publishes every diagnostic in one pass, positioned at
// the offending directory literals (not line 1).
func TestServeInvalidConfigMultipleDiags(t *testing.T) {
	dir, uri, cfgPath := goFixture(t, "found one")
	body := "export default {\n" + // line 1
		"  version: 1,\n" + // line 2
		"  nodeTypes: { Thing: { type: \"*Thing\" } },\n" + // line 3
		"  directories: [\n" + // line 4
		"    { id: \"features\", path: \"features/**\", canContain: [], canNotContain: [] },\n" + // line 5
		"    { id: \"host\", path: \"host/**\" },\n" + // line 6
		"  ],\n" +
		"  rules: [],\n" +
		"};\n"
	if err := os.WriteFile(cfgPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	inW, out, done := serveFixture(t, dir)
	defer func() { _ = inW.Close() }()
	init := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"rootUri":"file:///` + filepath.ToSlash(dir) + `","capabilities":{}}}`
	for _, m := range []string{
		init,
		`{"jsonrpc":"2.0","method":"initialized","params":{}}`,
		`{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":{"uri":"` + uri + `","languageId":"go","version":1,"text":` + jsonString(fixtureSrc()) + `}}}`,
	} {
		_, _ = io.WriteString(inW, frame(m))
	}
	waitForOutput(t, out, `"code":"backbone/config/directories-mode-invalid"`)
	text := out.String()
	if n := strings.Count(text, `"code":"backbone/config/directories-mode-invalid"`); n != 2 {
		t.Fatalf("got %d directories-mode-invalid diagnostics, want 2:\n%s", n, text)
	}
	for _, want := range []string{`directory entry \"features\"`, `directory entry \"host\"`, `"line":4`, `"line":5`} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %s in diagnostics:\n%s", want, text)
		}
	}
	shutdownServer(t, inW, done)
}

// TestServeSignatureAt: backbone/signatureAt resolves the tracked
// signature (result type) of the function at a position through
// the staged adapter bridge, and errors clearly off-function.
func TestServeSignatureAt(t *testing.T) {
	dir, uri, _ := goFixture(t, "found one")
	inW, out, done := serveFixture(t, dir)
	defer func() { _ = inW.Close() }()
	init := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"rootUri":"file:///` + filepath.ToSlash(dir) + `","capabilities":{"general":{"positionEncodings":["utf-8","utf-16"]}}}}`
	for _, m := range []string{
		init,
		`{"jsonrpc":"2.0","method":"initialized","params":{}}`,
		`{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":{"uri":"` + uri + `","languageId":"go","version":1,"text":` + jsonString(fixtureSrc()) + `}}}`,
	} {
		_, _ = io.WriteString(inW, frame(m))
	}
	waitForOutput(t, out, "found one")
	// Line 6 (1-based) is func MakeThing(in In) *Thing in src/a.go;
	// character 10 sits inside the function name.
	ask := func(id, line, ch int) {
		m := fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"backbone/signatureAt","params":{"textDocument":{"uri":"%s"},"position":{"line":%d,"character":%d}}}`,
			id, uri, line, ch)
		_, _ = io.WriteString(inW, frame(m))
	}
	ask(99, 5, 10)
	waitForOutput(t, out, `"signature":"*example.com/fix/src.Thing"`)
	ask(100, 0, 0)
	waitForOutput(t, out, "no function declaration at this position")
	shutdownServer(t, inW, done)
}

// invalidConfigText is a config whose directories entry sets two
// containment modes (invalid).
func invalidConfigText() string {
	return "export default {\n" +
		"  version: 1,\n" +
		"  nodeTypes: { Thing: { type: \"*Thing\" } },\n" +
		"  directories: [{ id: \"src\", path: \"src/**\", canNotContain: [], canContain: [\"languagePrimitives.go.type\"] }],\n" +
		"  rules: [],\n" +
		"};\n"
}

// TestServeConfigBufferEditWarns: editing backbone.config.mts in a
// buffer (unsaved) with an invalid configuration publishes a config
// diagnostic on the config file, without any save or watched-file
// event; editing it back to a valid configuration clears the
// diagnostic. The initialize reply also advertises save sync so
// clients send didSave (which triggers the full run).
func TestServeConfigBufferEditWarns(t *testing.T) {
	dir, uri, cfgPath := goFixture(t, "found one")
	inW, out, done := serveFixture(t, dir)
	defer func() { _ = inW.Close() }()
	init := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"rootUri":"file:///` + filepath.ToSlash(dir) + `","capabilities":{"general":{"positionEncodings":["utf-8","utf-16"]}}}}`
	for _, m := range []string{
		init,
		`{"jsonrpc":"2.0","method":"initialized","params":{}}`,
		`{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":{"uri":"` + uri + `","languageId":"go","version":1,"text":` + jsonString(fixtureSrc()) + `}}}`,
	} {
		_, _ = io.WriteString(inW, frame(m))
	}
	waitForOutput(t, out, "found one")
	if !strings.Contains(out.String(), `"save":true`) {
		t.Fatalf("initialize reply does not advertise save sync:\n%s", out.String())
	}
	cfgPathSlash := filepath.ToSlash(cfgPath)
	if !strings.HasPrefix(cfgPathSlash, "/") {
		cfgPathSlash = "/" + cfgPathSlash
	}
	cfgURI := (&url.URL{Scheme: "file", Path: cfgPathSlash}).String()
	// Open the config in a buffer and break it (disk stays valid).
	_, _ = io.WriteString(inW, frame(`{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":{"uri":"`+cfgURI+`","languageId":"typescript","version":1,"text":`+jsonString(invalidConfigText())+`}}}`))
	waitForOutput(t, out, `"code":"backbone/config/directories-mode-invalid"`)
	if !strings.Contains(out.String(), `"uri":"`+cfgURI+`"`) {
		t.Fatalf("config diagnostic not published on the config URI:\n%s", out.String())
	}
	// Edit the buffer back to the valid on-disk text: diag clears.
	validText, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	empty := `"diagnostics":[],"uri":"` + cfgURI + `"`
	before := strings.Count(out.String(), empty)
	_, _ = io.WriteString(inW, frame(`{"jsonrpc":"2.0","method":"textDocument/didChange","params":{"textDocument":{"uri":"`+cfgURI+`","version":2},"contentChanges":[{"text":`+jsonString(string(validText))+`}]}}`))
	waitForCount(t, out, empty, before+1)
	shutdownServer(t, inW, done)
}

// TestServeConfigDiagSurvivesOpen: with an invalid config already on
// disk at startup, opening the config document must not wipe the
// startup config diagnostic with an empty publish.
func TestServeConfigDiagSurvivesOpen(t *testing.T) {
	dir, _, cfgPath := goFixture(t, "found one")
	if err := os.WriteFile(cfgPath, []byte(invalidConfigText()), 0o644); err != nil {
		t.Fatal(err)
	}
	inW, out, done := serveFixture(t, dir)
	defer func() { _ = inW.Close() }()
	init := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"rootUri":"file:///` + filepath.ToSlash(dir) + `","capabilities":{}}}`
	for _, m := range []string{
		init,
		`{"jsonrpc":"2.0","method":"initialized","params":{}}`,
	} {
		_, _ = io.WriteString(inW, frame(m))
	}
	code := `"code":"backbone/config/directories-mode-invalid"`
	waitForCount(t, out, code, 1)
	cfgPathSlash := filepath.ToSlash(cfgPath)
	if !strings.HasPrefix(cfgPathSlash, "/") {
		cfgPathSlash = "/" + cfgPathSlash
	}
	cfgURI := (&url.URL{Scheme: "file", Path: cfgPathSlash}).String()
	_, _ = io.WriteString(inW, frame(`{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":{"uri":"`+cfgURI+`","languageId":"typescript","version":1,"text":`+jsonString(invalidConfigText())+`}}}`))
	// The local run for the opened config re-reports the error; the
	// diagnostic must be published again after the open (the open's
	// own publish must not be the last word on this URI).
	waitForCount(t, out, code, 2)
	shutdownServer(t, inW, done)
}

// TestServeStartupRun: the startup full run happens in the
// background without waiting for `initialized`.
func TestServeStartupRun(t *testing.T) {
	dir, uri, _ := goFixture(t, "startup found")
	inW, out, done := serveFixture(t, dir)
	defer func() { _ = inW.Close() }()
	_, _ = io.WriteString(inW, frame(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"rootUri":"file:///`+filepath.ToSlash(dir)+`"}}`))
	_, _ = io.WriteString(inW, frame(`{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":{"uri":"`+uri+`","languageId":"go","version":1,"text":`+jsonString(fixtureSrc())+`}}}`))
	// No `initialized` notification: irStatus proves the startup
	// full run completed on its own.
	waitForOutput(t, out, "backbone/irStatus")
	shutdownServer(t, inW, done)
}

// TestServeRerun: irStatus names the scanned languages, and
// backbone/rerun (sent after the client builds a missing adapter)
// starts another full run.
func TestServeRerun(t *testing.T) {
	dir, _, _ := goFixture(t, "rerun found")
	inW, out, done := serveFixture(t, dir)
	defer func() { _ = inW.Close() }()
	_, _ = io.WriteString(inW, frame(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"rootUri":"file:///`+filepath.ToSlash(dir)+`"}}`))
	_, _ = io.WriteString(inW, frame(`{"jsonrpc":"2.0","method":"initialized","params":{}}`))
	waitForOutput(t, out, `"languages":["go"]`)
	n := strings.Count(out.String(), "backbone/irStatus")
	_, _ = io.WriteString(inW, frame(`{"jsonrpc":"2.0","method":"backbone/rerun","params":null}`))
	waitForCount(t, out, "backbone/irStatus", n+1)
	shutdownServer(t, inW, done)
}

// TestServeCodegenOutputs: full runs write generator
// outputs, results on those files (outside the scan) are published
// under the output's URI, the client is asked to watch the generator
// files, and a watched change to an output reruns the pipeline and
// clears the fixed result while keeping the written region.
func TestServeCodegenOutputs(t *testing.T) {
	dir, _, _ := goFixture(t, "unused")
	cfg := "export default {\n" +
		"  version: 1,\n" +
		"  nodeTypes: { Thing: { type: \"*Thing\" } },\n" +
		"  directories: [{ id: \"src\", path: \"src/**\", canNotContain: [] }],\n" +
		"  codegen: { globalConfig: { tokenShape: { start: \"{{\", end: \"}}\" } }, generators: [\n" +
		"    { id: \"thing-doc\", subject: \"Thing\", template: \"tmpl.md\", output: \"gen/out.md\",\n" +
		"      fill: { start: \"<!--{{key}}-->\", end: \"<!--/{{key}}-->\" },\n" +
		"      unfilled: { operand: \"fill.content\", op: \"matches\", value: { regex: \"TODO\" } } },\n" +
		"  ] },\n" +
		"};\n"
	tmpl := "# Thing\n{{fill \"about\"}}TODO{{/fill}}\n"
	for rel, body := range map[string]string{"backbone.config.mts": cfg, "tmpl.md": tmpl, "gen/out.md": "old\n"} {
		abs := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	outAbs := filepath.Join(dir, "gen", "out.md")
	outURI := pathToURI(outAbs)
	inW, out, done := serveFixture(t, dir)
	for _, m := range []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"rootUri":"` + pathToURI(dir) + `","capabilities":{"workspace":{"didChangeWatchedFiles":{"dynamicRegistration":true}}}}}`,
		`{"jsonrpc":"2.0","method":"initialized","params":{}}`,
	} {
		_, _ = io.WriteString(inW, frame(m))
	}
	waitForOutput(t, out, "'about' is not filled in")
	raw := out.String()
	if !strings.Contains(raw, `"uri":"`+outURI+`"`) {
		t.Fatalf("unfilled region not published under %s:\n%s", outURI, raw)
	}
	if strings.Contains(raw, "out of date") {
		t.Fatalf("full run reported a stale output instead of writing it:\n%s", raw)
	}
	written := "# Thing\n<!--about-->TODO<!--/about-->\n"
	if b, err := os.ReadFile(outAbs); err != nil || string(b) != written {
		t.Fatalf("output = %q, %v; want %q", b, err, written)
	}
	if !strings.Contains(raw, `"method":"client/registerCapability"`) || !strings.Contains(raw, `"pattern":"gen/out.md"`) || !strings.Contains(raw, `"pattern":"tmpl.md"`) {
		t.Fatalf("generator files not registered for watching:\n%s", raw)
	}
	// The client's response to the registration is not a request.
	_, _ = io.WriteString(inW, frame(`{"jsonrpc":"2.0","id":"backbone-1","result":null}`))
	filled := "# Thing\n<!--about-->A thing.<!--/about-->\n"
	if err := os.WriteFile(outAbs, []byte(filled), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(inW, frame(`{"jsonrpc":"2.0","method":"workspace/didChangeWatchedFiles","params":{"changes":[{"uri":"`+outURI+`","type":2}]}}`))
	waitForOutput(t, out, `{"diagnostics":[],"uri":"`+outURI+`"}`)
	if b, _ := os.ReadFile(outAbs); string(b) != filled {
		t.Fatalf("written region not kept: %q", b)
	}
	if strings.Contains(out.String(), `"id":"backbone-1","error"`) {
		t.Fatalf("server answered the client's response:\n%s", out.String())
	}
	shutdownServer(t, inW, done)
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
