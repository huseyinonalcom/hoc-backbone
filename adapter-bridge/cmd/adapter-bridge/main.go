// Command adapter-bridge is the kernel-side request router for
// language adapters. The kernel invokes it as
//
//	adapter-bridge <language> <op> [args...]
//
// with the request JSON on stdin. The bridge maps the language to
// its payload under the sibling adapters/ directory (the adapter
// binary for Go; node on dist/cli.js for TS unless the tree carries
// a compiled backbone-adapter-ts binary; the compiled
// backbone-adapter-dart binary when present, else dart on the Dart
// sources), forwards the
// operation arguments and stdio unchanged, and propagates the
// payload's exit code. It parses no request, walks nothing, and
// filters nothing: routing is its only job.
//
// The kernel never names a payload. Configured directory
// languages travel in the routing argument; adapter plugins
// declared in config will join the same way later (see
// todo/roadmap.md). It is not an adapter: it is the staging
// machinery that gives every adapter one uniform face.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
)

// knownLanguages is the routing table: language token (as sent by
// the kernel) to payload location under adapters/.
var knownLanguages = map[string]bool{
	"go":   true,
	"ts":   true,
	"dart": true,
}

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "adapter-bridge: usage: adapter-bridge <language> <op> [args...]")
		os.Exit(2)
	}
	lang := os.Args[1]
	if !knownLanguages[lang] {
		fmt.Fprintf(os.Stderr, "adapter-bridge: unknown language %q (expected go, ts or dart)\n", lang)
		os.Exit(2)
	}
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "adapter-bridge: cannot resolve own path:", err)
		os.Exit(2)
	}
	dir := filepath.Dir(exe)
	args := os.Args[2:]
	var cmd *exec.Cmd
	switch lang {
	case "go":
		name := "backbone-adapter-go"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		target := filepath.Join(dir, "adapters", "go", name)
		cmd = exec.Command(target, args...)
	case "ts":
		cmd = tsCommand(dir, args)
	case "dart":
		cmd = dartCommand(dir, args)
	}
	cmd.Stdin = os.Stdin

	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			if ws, ok := ee.Sys().(syscall.WaitStatus); ok {
				os.Exit(ws.ExitStatus())
			}
		}
		fmt.Fprintln(os.Stderr, "adapter-bridge: exec failed:", err)
		os.Exit(1)
	}
}

// tsCommand builds the TS payload command: the compiled
// backbone-adapter-ts binary when the payload carries one (release
// trees), otherwise node on dist/cli.js (source-staged payloads).
func tsCommand(dir string, args []string) *exec.Cmd {
	name := "backbone-adapter-ts"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	target := filepath.Join(dir, "adapters", "ts", name)
	if _, err := os.Stat(target); err == nil {
		return exec.Command(target, args...)
	}
	script := filepath.Join(dir, "adapters", "ts", "dist", "cli.js")
	return exec.Command("node", append([]string{script}, args...)...)
}

// dartCommand builds the Dart payload command: the compiled
// backbone-adapter-dart binary when the payload carries one
// (release trees), otherwise dart on the staged Dart sources.
func dartCommand(dir string, args []string) *exec.Cmd {
	name := "backbone-adapter-dart"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	target := filepath.Join(dir, "adapters", "dart", name)
	if _, err := os.Stat(target); err == nil {
		return exec.Command(target, args...)
	}
	script := filepath.Join(dir, "adapters", "dart", "bin", "backbone_adapter_dart.dart")
	return exec.Command("dart", append([]string{script}, args...)...)
}
