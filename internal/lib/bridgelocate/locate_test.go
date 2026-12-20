package bridgelocate

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLocateOrder(t *testing.T) {
	dir := t.TempDir()
	kernelExe := filepath.Join(dir, "backbone")
	name := bridgeExeName()
	cand := filepath.Join(dir, name)
	if err := os.WriteFile(cand, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, tried := Locate(kernelExe, []string{"PATH="})
	if got != cand {
		t.Fatalf("got %q want %q (tried %v)", got, cand, tried)
	}
}
