//go:build unix

package housekeeping

import (
	"fmt"
	"io"
	"os"
	"syscall"
)

func flock(f *os.File, stderr io.Writer) error {
	fd := int(f.Fd())
	err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)
	if err == syscall.EWOULDBLOCK || err == syscall.EAGAIN {
		fmt.Fprintln(stderr, "backbone: waiting for lock")
		return syscall.Flock(fd, syscall.LOCK_EX)
	}
	return err
}

func funlock(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
}
