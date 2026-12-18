package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/protocol"
)

func TestDescribe(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"--describe"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("exit %d stderr %s", code, stderr.String())
	}
	var d protocol.Describe
	if err := json.Unmarshal(stdout.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	if d.Adapter != "backbone-adapter-go" || d.Protocol != 2 || d.Language != "go" {
		t.Fatalf("%+v", d)
	}
	if d.Toolchain == nil || d.Toolchain.Name != "go" || d.Toolchain.Version == "" {
		t.Fatalf("toolchain %+v", d.Toolchain)
	}
	if len(d.ImmutableRoots) == 0 {
		t.Fatal("immutableRoots missing")
	}
}

func TestHarvestRoundTrip(t *testing.T) {
	root := t.TempDir()
	src := "package demo\n\nfunc Hello() string { return \"hi\" }\n"
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/demo\n\ngo 1.23\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	req := protocol.HarvestRequest{
		Protocol: 2, Op: "harvest", RepoRoot: root, Language: "go",
		Scope: []string{"a.go"}, Emit: []string{"a.go"},
		Settings: map[string]any{"trackedTypes": []any{}},
	}
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := run([]string{"harvest"}, bytes.NewReader(raw), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d stderr %s", code, stderr.String())
	}
	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	var kinds []string
	var endFiles int
	for _, ln := range lines {
		var m map[string]any
		if err := json.Unmarshal([]byte(ln), &m); err != nil {
			t.Fatalf("bad NDJSON %q: %v", ln, err)
		}
		kinds = append(kinds, m["record"].(string))
		if m["record"] == "end" {
			endFiles = int(m["files"].(float64))
		}
		if m["record"] == "unit" {
			if _, ok := m["reads"]; !ok {
				t.Fatalf("unit without reads: %s", ln)
			}
		}
		if m["record"] == "file" {
			if _, ok := m["generated"]; !ok {
				t.Fatalf("file without generated: %s", ln)
			}
			if _, ok := m["declarations"]; !ok {
				t.Fatalf("file without declarations: %s", ln)
			}
		}
	}
	if len(kinds) == 0 || kinds[len(kinds)-1] != "end" || endFiles != 1 {
		t.Fatalf("records %v endFiles %d", kinds, endFiles)
	}
	// Empty emit: request-level records still arrive, no file records.
	req.Emit = []string{}
	raw, _ = json.Marshal(req)
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"harvest"}, bytes.NewReader(raw), &stdout, &stderr); code != 0 {
		t.Fatalf("empty-emit exit %d stderr %s", code, stderr.String())
	}
	if strings.Contains(stdout.String(), `"record":"file"`) {
		t.Fatalf("empty emit produced file records: %s", stdout.String())
	}
}

func TestHarvestBadRequest(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"harvest"}, strings.NewReader("not json"), &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit %d", code)
	}
}
