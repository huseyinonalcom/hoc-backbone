package lsp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/huseyinonalcom/hoc-backbone/internal/ir"
	"github.com/huseyinonalcom/hoc-backbone/internal/lifecycle"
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
		// short fixed budget (§22 run latency is Phase 5 work).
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
// server answers initialize and shutdown instead of exiting (§2.3),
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

// TestConvertColEncodings (§1): code-point columns convert to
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

// TestResultFileRangeBackboneID (§22.3): a backbone-id-only result
// resolves its file and range from the last full IR's node.
func TestResultFileRangeBackboneID(t *testing.T) {
	out := &lifecycle.FullOutput{Doc: &ir.IR{Nodes: []ir.Node{{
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

// TestServeWatchedConfigFile (§22.3): a didChangeWatchedFiles for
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
	cfgURI := "file:///" + filepath.ToSlash(cfgPath)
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

// TestServeStartupRun (§22.3): the startup full run happens in the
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

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
