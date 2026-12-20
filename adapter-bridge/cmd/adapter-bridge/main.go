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
// ROADMAP.md). It is not an adapter: it is the staging
// machinery that gives every adapter one uniform face.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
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
	if args[0] == "--payload-hash" {
		sum, err := payloadHash(dir, lang)
		if err != nil {
			fmt.Fprintln(os.Stderr, "adapter-bridge:", err)
			os.Exit(1)
		}
		fmt.Println(sum)
		return
	}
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

// payloadFiles are the files that make up lang's payload as the
// commands below would run it: the compiled binary when present,
// otherwise the scripts the interpreter loads. Interpreters and
// toolchains are not included; the kernel keys them by version.
func payloadFiles(dir, lang string) []string {
	exe := func(name string) string {
		if runtime.GOOS == "windows" {
			return name + ".exe"
		}
		return name
	}
	switch lang {
	case "go":
		return []string{filepath.Join(dir, "adapters", "go", exe("backbone-adapter-go"))}
	case "ts":
		if bin := filepath.Join(dir, "adapters", "ts", exe("backbone-adapter-ts")); fileExists(bin) {
			return []string{bin}
		}
		return []string{filepath.Join(dir, "adapters", "ts", "dist")}
	case "dart":
		if bin := filepath.Join(dir, "adapters", "dart", exe("backbone-adapter-dart")); fileExists(bin) {
			return []string{bin}
		}
		return []string{filepath.Join(dir, "adapters", "dart", "bin"), filepath.Join(dir, "adapters", "dart", "lib")}
	}
	return nil
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// payloadHash is the SHA-256 over the relative path and contents of
// every file of lang's payload, in path order, so a rebuilt adapter
// changes it even when its version does not.
func payloadHash(dir, lang string) (string, error) {
	var files []string
	for _, root := range payloadFiles(dir, lang) {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() {
				files = append(files, p)
			}
			return nil
		})
		if err != nil {
			return "", err
		}
	}
	sort.Strings(files)
	h := sha256.New()
	for _, p := range files {
		rel, _ := filepath.Rel(dir, p)
		fmt.Fprintf(h, "%s\x00", filepath.ToSlash(rel))
		f, err := os.Open(p)
		if err != nil {
			return "", err
		}
		_, err = io.Copy(h, f)
		f.Close()
		if err != nil {
			return "", err
		}
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// tsCommand builds the TS payload command: node on the built
// dist/cli.js.
func tsCommand(dir string, args []string) *exec.Cmd {
	script := filepath.Join(dir, "adapters", "ts", "dist", "cli.js")
	return exec.Command("node", append([]string{script}, args...)...)
}

// dartCommand builds the Dart payload command: the
// backbone-adapter-dart executable when the client build compiled
// one, otherwise dart on the staged Dart sources.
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
