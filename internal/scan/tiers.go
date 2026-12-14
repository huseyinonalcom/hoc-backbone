// Package scan is the scan set and the three file tiers (§6.1–§6.3).
package scan

import "github.com/hoc/backbone/internal/stub"

// Tier is how the kernel may touch a path (§6.1).
type Tier int

const (
	// TierNone means the path is outside this run.
	TierNone Tier = iota
	// TierScanned files are read, hashed, and harvested. They appear in the IR.
	TierScanned
	// TierWalked paths are listed and statted, and the first 1 KiB may be read
	// for a backbone header. They appear only as output paths.
	TierWalked
	// TierResolution paths are read as needed for config, types, and codegen
	// inputs. They appear only as import targets, external refs, inlined
	// constants, and output status.
	TierResolution
)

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

// ScanSet computes the scan set from lowered directory entries.
//
// TODO(§6.1): walk roots, governing entry, output masks, symlink policy.
// TODO(§6.2): opt-in of an excluded walk root, and .gitignore patterns that
// match the walk root itself.
// TODO(§6.3): gitignore(5) last-match-wins, no git binary.
func ScanSet(root string) ([]string, error) {
	return nil, stub.TODO("§6.1", "scan set")
}
