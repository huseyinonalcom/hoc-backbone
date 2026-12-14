// Package harness is the §24 conformance skeleton.
// Implemented fixtures run the kernel. Fixture-only trees are checked for the
// source files the spec names; golden outputs are not compared yet.
package harness

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/hoc/backbone/internal/cli"
)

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
	Expect  struct {
		ExitCode int    `json:"exitCode"`
		Stdout   string `json:"stdout"`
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
			if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
				t.Errorf("%s missing %s", a.ID, name)
			}
		}
		if a.Status == "implemented" {
			t.Run(a.ID, func(t *testing.T) { runImplemented(t, dir, a) })
		}
	}
	if !seen["empty-config"] || !seen["helper-collapse"] || !seen["recommended-silent"] {
		t.Fatal("required §24 areas missing from the manifest")
	}
}

func runImplemented(t *testing.T, src string, a area) {
	t.Helper()
	dest := t.TempDir()
	if err := copyTree(src, dest); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	// Pass an environment without CI so housekeeping is not skipped (§3.5).
	code := cli.Main(append(append([]string{}, a.Command...), "--root", dest), &stdout, &stderr, []string{}, func() (string, error) {
		return dest, nil
	})
	if code != a.Expect.ExitCode {
		t.Fatalf("exit %d stderr %s", code, stderr.String())
	}
	if stdout.String() != a.Expect.Stdout {
		t.Fatalf("stdout %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr %s", stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dest, ".backbone", "NOTE.md")); err != nil {
		t.Fatal("empty configuration should write NOTE.md")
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
		if base == "fixture.json" || base == "expected" {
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
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}
