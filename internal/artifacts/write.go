// Package artifacts writes kernel files atomically (§3.8) and removes the
// set §15.2 deletes on a tool error.
package artifacts

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
)

// WriteAtomic writes data to path by creating a temporary file in the same
// directory and renaming it into place (§3.8).
func WriteAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, werr := f.Write(data)
	cerr := f.Close()
	if werr != nil {
		os.Remove(tmp)
		return werr
	}
	if cerr != nil {
		os.Remove(tmp)
		return cerr
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// RemoveAll removes path if it exists.
func RemoveAll(path string) error {
	err := os.RemoveAll(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// CleanToolError deletes the artifacts §15.2 removes. Hook logs and crash
// reports already written are left in place. The caller deletes the run
// directory as well.
func CleanToolError(root string) error {
	bb := filepath.Join(root, ".backbone")
	paths := []string{
		filepath.Join(bb, "artifacts", "run"),
		filepath.Join(bb, "artifacts", "ir", "ir.json"),
		filepath.Join(bb, "artifacts", "graph", "graph.json"),
		filepath.Join(bb, "artifacts", "graph", "graph.mmd"),
		filepath.Join(bb, "artifacts", "graph", "graph.dot"),
		filepath.Join(bb, "artifacts", "config", "config.json"),
		filepath.Join(bb, "artifacts", "config", "inputs.json"),
		filepath.Join(bb, "types", "repo.d.ts"),
		filepath.Join(bb, "NOTE.md"),
		filepath.Join(bb, "reports"),
	}
	for _, p := range paths {
		if err := RemoveAll(p); err != nil {
			return err
		}
	}
	return nil
}

// ConfigHash is "sha256:" + hex(SHA-256(canonical lowered config without LF)) (§4.6).
func ConfigHash(canonical []byte) string {
	sum := sha256.Sum256(canonical)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// SHA256Hex is the hex digest used by inputs.json (§4.6).
func SHA256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// NewRunID returns a unique run id (§15.5). This starter uses 32 hex
// characters from crypto/rand. A ULID is a TODO(§15.5).
func NewRunID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
