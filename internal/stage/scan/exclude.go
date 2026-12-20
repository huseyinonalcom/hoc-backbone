// Package scan computes the scan set.
package scan

// alwaysExcluded reports directory names the walk skips at any depth below
// the walk root: node_modules, .git, .backbone, Go vendor/ next to
// go.mod, and Dart .dart_tool/.
func alwaysExcluded(name string) bool {
	switch name {
	case "node_modules", ".git", ".backbone", ".dart_tool":
		return true
	default:
		return false
	}
}
