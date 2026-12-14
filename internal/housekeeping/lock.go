package housekeeping

import (
	"io"
	"os"
	"path/filepath"
)

// Lock is the exclusive advisory lock on .backbone/lock (§3.8).
type Lock struct {
	f *os.File
}

// Acquire creates .backbone/ if needed and locks .backbone/lock until Release.
// A second process prints "backbone: waiting for lock" to stderr and waits.
func Acquire(root string, stderr io.Writer) (*Lock, error) {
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
	return &Lock{f: f}, nil
}

// Release unlocks and closes the lock file.
func (l *Lock) Release() {
	if l == nil || l.f == nil {
		return
	}
	_ = funlock(l.f)
	_ = l.f.Close()
	l.f = nil
}
