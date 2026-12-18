package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestKnownLanguages(t *testing.T) {
	for _, lang := range []string{"go", "ts", "dart"} {
		if !knownLanguages[lang] {
			t.Errorf("knownLanguages[%q] = false, want true", lang)
		}
	}
	for _, lang := range []string{"", "GO", "Go", "rust", "backbone-adapter-go", "go.exe"} {
		if knownLanguages[lang] {
			t.Errorf("knownLanguages[%q] = true, want false", lang)
		}
	}
}

func TestTSCommandPrefersCompiledBinary(t *testing.T) {
	dir := t.TempDir()
	payloadDir := filepath.Join(dir, "adapters", "ts")
	if err := os.MkdirAll(payloadDir, 0o755); err != nil {
		t.Fatal(err)
	}
	name := "backbone-adapter-ts"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	binary := filepath.Join(payloadDir, name)

	cmd := tsCommand(dir, []string{"--describe"})
	script := filepath.Join(payloadDir, "dist", "cli.js")
	if filepath.Base(cmd.Path) != "node" && filepath.Base(cmd.Path) != "node.exe" {
		t.Errorf("without binary: Path = %q, want node fallback", cmd.Path)
	}
	if len(cmd.Args) != 3 || cmd.Args[1] != script || cmd.Args[2] != "--describe" {
		t.Errorf("without binary: Args = %v, want [node %s --describe]", cmd.Args, script)
	}

	if err := os.WriteFile(binary, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd = tsCommand(dir, []string{"harvest"})
	if cmd.Path != binary {
		t.Errorf("with binary: Path = %q, want %q", cmd.Path, binary)
	}
	if len(cmd.Args) != 2 || cmd.Args[1] != "harvest" {
		t.Errorf("with binary: Args = %v, want [%s harvest]", cmd.Args, binary)
	}
}

func TestDartCommandPrefersCompiledBinary(t *testing.T) {
	dir := t.TempDir()
	payloadDir := filepath.Join(dir, "adapters", "dart")
	if err := os.MkdirAll(payloadDir, 0o755); err != nil {
		t.Fatal(err)
	}
	name := "backbone-adapter-dart"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	binary := filepath.Join(payloadDir, name)

	cmd := dartCommand(dir, []string{"--describe"})
	script := filepath.Join(payloadDir, "bin", "backbone_adapter_dart.dart")
	if filepath.Base(cmd.Path) != "dart" && filepath.Base(cmd.Path) != "dart.exe" && filepath.Base(cmd.Path) != "dart.bat" {
		t.Errorf("without binary: Path = %q, want dart fallback", cmd.Path)
	}
	if len(cmd.Args) != 3 || cmd.Args[1] != script || cmd.Args[2] != "--describe" {
		t.Errorf("without binary: Args = %v, want [dart %s --describe]", cmd.Args, script)
	}

	if err := os.WriteFile(binary, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd = dartCommand(dir, []string{"harvest"})
	if cmd.Path != binary {
		t.Errorf("with binary: Path = %q, want %q", cmd.Path, binary)
	}
	if len(cmd.Args) != 2 || cmd.Args[1] != "harvest" {
		t.Errorf("with binary: Args = %v, want [%s harvest]", cmd.Args, binary)
	}
}
