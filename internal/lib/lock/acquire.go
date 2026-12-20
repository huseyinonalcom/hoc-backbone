// Package lock takes the exclusive advisory lock on .backbone/lock.
package lock

import (
	"io"
	"os"
	"path/filepath"
)

// Acquire creates .backbone/ if needed and locks .backbone/lock until
// the returned release func runs. A second process prints
// "backbone: waiting for lock" to stderr and waits.
func Acquire(root string, stderr io.Writer) (release func(), err error) {
	dir := filepath.Join(root, ".backbone")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := flock(f, stderr); err != nil {
		f.Close()
		return nil, err
	}
	released := false
	return func() {
		if released {
			return
		}
		released = true
		_ = funlock(f)
		_ = f.Close()
	}, nil
}
