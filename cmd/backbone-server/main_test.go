package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestParseServerArgs(t *testing.T) {
	opt, err := parse(nil)
	if err != nil || opt.explicitRoot || opt.noHousekeeping {
		t.Fatalf("empty: %+v, %v", opt, err)
	}
	opt, err = parse([]string{"--root", "/repo", "--stdio"})
	if err != nil || !opt.explicitRoot || opt.root != "/repo" {
		t.Fatalf("root/stdio: %+v, %v", opt, err)
	}
	opt, err = parse([]string{"--root=/repo", "--no-housekeeping"})
	if err != nil || opt.root != "/repo" || !opt.noHousekeeping {
		t.Fatalf("root=/no-housekeeping: %+v, %v", opt, err)
	}
	for _, args := range [][]string{
		{"check"}, {"lsp"}, {"--check"}, {"--root"}, {"--root="},
		{"--root", "/a", "--root", "/b"}, {"--no-housekeeping=yes"}, {"--bogus"},
	} {
		if _, err := parse(args); err == nil {
			t.Errorf("parse(%v) succeeded, want error", args)
		}
	}
}

// The server with no command speaks LSP; on an empty configuration
// and immediate EOF it exits quietly.
func TestRunEmptyConfigEOF(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := run([]string{"--root", dir, "--no-housekeeping"}, bytes.NewReader(nil), &stdout, &stderr, nil, func() (string, error) { return dir, nil })
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
}
