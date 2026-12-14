//go:build !unix

package housekeeping

import (
	"io"
	"os"

	"github.com/hoc/backbone/internal/stub"
)

func flock(f *os.File, stderr io.Writer) error {
	return stub.TODO("§3.8", "non-unix advisory lock")
}

func funlock(f *os.File) error { return nil }
