// Package scan is the scan set and the three file tiers (§6.1–§6.3).
package scan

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

// ScanSet is the §6.1 scan-set computation; see Compute in scan.go.
