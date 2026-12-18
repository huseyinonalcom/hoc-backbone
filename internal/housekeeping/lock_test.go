package housekeeping

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"
)

// TestAcquireBlocksUntilRelease pins the §3.8 contract on every platform:
// a second Acquire prints "backbone: waiting for lock" and waits until the
// first holder releases.
func TestAcquireBlocksUntilRelease(t *testing.T) {
	root := t.TempDir()
	first, err := Acquire(root, &bytes.Buffer{})
	if err != nil {
		t.Fatalf("first Acquire: %v", err)
	}

	var stderr bytes.Buffer
	done := make(chan error, 1)
	go func() {
		second, err := Acquire(root, &stderr)
		if err == nil {
			defer second.Release()
		}
		done <- err
	}()

	select {
	case err := <-done:
		t.Fatalf("second Acquire returned %v while the first lock was held", err)
	case <-time.After(300 * time.Millisecond):
	}

	first.Release()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("second Acquire after release: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("second Acquire did not complete after release")
	}

	if got := stderr.String(); !strings.Contains(got, fmt.Sprintf("backbone: waiting for lock")) {
		t.Fatalf("second Acquire stderr = %q, want waiting-for-lock line", got)
	}
}
