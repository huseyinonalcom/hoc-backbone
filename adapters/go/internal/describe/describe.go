package describe

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/protocol"
)

// Version is this adapter's release version. The root VERSION file
// is the source of truth; scripts/check-versions.mjs enforces it.
const Version = "0.0.2"

// Describe is this adapter's --describe document.
func Describe() protocol.Describe {
	d := protocol.Describe{
		Adapter:        "backbone-adapter-go",
		AdapterVersion: Version,
		Protocol:       protocol.ProtocolVersion,
		Language:       "go",
	}
	if out, err := execGoVersion(); err == nil {
		d.Toolchain = out
	}
	d.ImmutableRoots = immutableRoots()
	return d
}

// immutableRoots lists directories whose contents are fixed by the
// toolchain version: GOROOT and the Go module cache.
func immutableRoots() []string {
	var roots []string
	if goroot := runtime.GOROOT(); goroot != "" {
		roots = append(roots, filepath.Clean(goroot))
	}
	modcache := os.Getenv("GOMODCACHE")
	if modcache == "" {
		gopath := os.Getenv("GOPATH")
		if gopath == "" {
			if home, err := os.UserHomeDir(); err == nil && home != "" {
				gopath = filepath.Join(home, "go")
			}
		}
		if gopath != "" {
			modcache = filepath.Join(gopath, "pkg", "mod")
		}
	}
	if modcache != "" {
		roots = append(roots, filepath.Clean(modcache))
	}
	return roots
}

func execGoVersion() (*protocol.Toolchain, error) {
	out, err := goVersionOutput()
	if err != nil {
		return nil, err
	}
	fields := strings.Fields(out)
	if len(fields) < 3 {
		return nil, fmt.Errorf("unexpected go version output")
	}
	return &protocol.Toolchain{Name: "go", Version: fields[2]}, nil
}

func goVersionOutput() (string, error) {
	out, err := exec.Command("go", "version").Output()
	return string(out), err
}
