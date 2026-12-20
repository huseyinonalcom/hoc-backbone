package normpath

import (
	"path/filepath"
	"runtime"
	"strings"
)

// normPath canonicalizes an absolute path for map keys: OS-cleaned,
// slash-separated, so scan-produced slash paths match loader-native
// backslash paths on Windows. Windows paths are case-insensitive
// (scan Abs via filepath.Abs gives G:\GitHub\..., the loader Dir form
// may give G:/github/...), so fold case there.
// Norm is the comparison form of a path: cleaned, slash-separated, and
// lower-cased on Windows.
func Norm(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" {
		p = strings.ToLower(p)
	}
	return filepath.ToSlash(p)
}
