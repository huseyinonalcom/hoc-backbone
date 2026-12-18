//go:build !unix && !windows

package housekeeping

import (
	"fmt"
	"io"
	"os"
	"time"
)

// flock on platforms without an advisory-lock syscall falls back
// to an exclusive-create sentinel beside the lock file. Unlike
// flock it does not release itself when the holder dies; delete
// the ".held" file to recover. This covers only exotic targets
// (plan9, js/wasm, wasip1) outside the supported set.
func flock(f *os.File, stderr io.Writer) error {
	sentinel := f.Name() + ".held"
	notified := false
	for {
		sf, err := os.OpenFile(sentinel, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o644)
		if err == nil {
			_ = sf.Close()
			return nil
		}
		if !os.IsExist(err) {
			return err
		}
		if !notified {
			fmt.Fprintln(stderr, "backbone: waiting for lock")
			notified = true
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func funlock(f *os.File) error {
	return os.Remove(f.Name() + ".held")
}
