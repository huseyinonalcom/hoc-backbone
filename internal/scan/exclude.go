// Package scan computes the scan set (§6.1–§6.3).
package scan

// AlwaysExcluded reports directory names the walk skips at any depth below
// the walk root (§6.2): node_modules, .git, .backbone, Go vendor/ next to
// go.mod, and Dart .dart_tool/.
func AlwaysExcluded(name string) bool {
	switch name {
	case "node_modules", ".git", ".backbone", ".dart_tool":
		return true
	default:
		return false
	}
}

// ScanSet is the §6.1 scan-set computation; see Compute in scan.go.
