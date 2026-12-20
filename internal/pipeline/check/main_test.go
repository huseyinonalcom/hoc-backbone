package check

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// TestMain stages the adapter bridge plus the Go payload once so
// Go fixtures harvest through the real external adapter behind the
// bridge, like every other language. There is no in-process
// path to fall back on.
func TestMain(m *testing.M) {
	if bridge, dir, err := stageBridge(); err == nil {
		os.Setenv("BACKBONE_ADAPTER_BRIDGE", bridge)
		defer os.RemoveAll(dir)
	} else {
		fmt.Fprintf(os.Stderr, "lifecycle tests: bridge staging unavailable (%v); Go-fixture tests may fail\n", err)
	}
	os.Exit(m.Run())
}

// stageBridge builds the bridge and the Go adapter payload into
// the staged layout (<dir>/adapter-bridge,
// <dir>/adapters/go/backbone-adapter-go) and returns
// the bridge path and the staging directory.
func stageBridge() (string, string, error) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		return "", "", err
	}
	tmpRoot := filepath.Join(root, ".gotmp")
	if err := os.MkdirAll(tmpRoot, 0o755); err != nil {
		return "", "", err
	}
	dir, err := os.MkdirTemp(tmpRoot, "backbone-test-bridge-*")
	if err != nil {
		return "", "", err
	}
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	payloadDir := filepath.Join(dir, "adapters", "go")
	if err := os.MkdirAll(payloadDir, 0o755); err != nil {
		return "", "", err
	}
	build := func(out, pkg, workdir string) error {
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", out, pkg)
		cmd.Dir = workdir
		if o, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("build %s: %w\n%s", pkg, err, o)
		}
		return nil
	}
	if err := build(filepath.Join(payloadDir, "backbone-adapter-go"+ext),
		"./cmd/backbone-adapter-go", filepath.Join(root, "adapters", "go")); err != nil {
		return "", "", err
	}
	bridge := filepath.Join(dir, "adapter-bridge"+ext)
	if err := build(bridge, "./cmd/adapter-bridge", filepath.Join(root, "adapter-bridge")); err != nil {
		return "", "", err
	}
	return bridge, dir, nil
}

// harvestObserver, when set, receives the harvest timings of runs that
// pass testObserve.
var harvestObserver func(kind string, n int, d time.Duration)

func testObserve(kind string, n int, d time.Duration) {
	if harvestObserver != nil {
		harvestObserver(kind, n, d)
	}
}
