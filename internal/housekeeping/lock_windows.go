//go:build windows

package housekeeping

import (
	"fmt"
	"io"
	"os"
	"syscall"
	"unsafe"
)

// lockFileEx and unlockFileEx are resolved lazily from kernel32 so the
// kernel stays dependency-free (§3.8 Windows form).
var (
	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	lockFileExProc   = kernel32.NewProc("LockFileEx")
	unlockFileExProc = kernel32.NewProc("UnlockFileEx")
)

const (
	lockfileExclusiveLock                 = 0x00000002
	lockfileFailImmediately               = 0x00000001
	errorLockViolation      syscall.Errno = 33
)

// overlapped is the zero OVERLAPPED Win32 expects for a process-file lock
// at offset 0 (§3.8): all fields zero, the event handle unused.
type overlapped struct {
	internal     uintptr
	internalHigh uintptr
	offset       uint32
	offsetHigh   uint32
	event        uintptr
}

func lockFile(f *os.File, exclusive bool, failImmediately bool) error {
	flags := uint32(0)
	if exclusive {
		flags |= lockfileExclusiveLock
	}
	if failImmediately {
		flags |= lockfileFailImmediately
	}
	var ov overlapped
	r1, _, err := lockFileExProc.Call(
		f.Fd(),
		uintptr(flags),
		0,
		1, // lock one byte at offset 0
		0,
		uintptr(unsafe.Pointer(&ov)),
	)
	if r1 == 0 {
		return err
	}
	return nil
}

func flock(f *os.File, stderr io.Writer) error {
	err := lockFile(f, true, true)
	if err == nil {
		return nil
	}
	if errno, ok := err.(syscall.Errno); !ok || errno != errorLockViolation {
		return err
	}
	fmt.Fprintln(stderr, "backbone: waiting for lock")
	return lockFile(f, true, false)
}

func funlock(f *os.File) error {
	var ov overlapped
	r1, _, err := unlockFileExProc.Call(
		f.Fd(),
		0,
		1,
		0,
		uintptr(unsafe.Pointer(&ov)),
	)
	if r1 == 0 {
		return err
	}
	return nil
}
