// Package root resolves the repository root (§3.1).
package root

import (
	"fmt"
	"os"
	"path/filepath"
)

// Find returns the repo root. explicit wins. Otherwise the nearest ancestor
// of cwd (inclusive) that contains backbone.config.mts, else the nearest that
// contains .git, else cwd.
func Find(cwd, explicit string) (string, error) {
	if explicit != "" {
		abs, err := filepath.Abs(explicit)
		if err != nil {
			return "", err
		}
		info, err := os.Stat(abs)
		if err != nil || !info.IsDir() {
			return "", fmt.Errorf("--root %s is not a directory", explicit)
		}
		return abs, nil
	}
	abs, err := filepath.Abs(cwd)
	if err != nil {
		return "", err
	}
	if dir, ok := walk(abs, "backbone.config.mts"); ok {
		return dir, nil
	}
	if dir, ok := walk(abs, ".git"); ok {
		return dir, nil
	}
	return abs, nil
}

func walk(start, name string) (string, bool) {
	dir := start
	for {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}
