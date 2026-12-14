// Package cache is the optional harvest cache and the command-generator cache (§23).
// Deleting .backbone/cache/ must not change outputs.
package cache

import "github.com/hoc/backbone/internal/stub"

// HarvestKeyInputs are the inputs of a unit cache key (§23).
type HarvestKeyInputs struct {
	ReadSet          []Read
	ScanSet          []string
	LoweredConfig    []byte
	Env              []string
	RepoRoot         string
	KernelVersion    string
	AdapterVersion   string
	ToolchainVersion string
}

// Read is one read-set entry. SHA256 is nil when the path was absent.
// A directory path ends in / and is hashed over sorted entry names.
type Read struct {
	Path   string
	SHA256 *string
}

// UnitKey is the SHA-256 harvest-cache key.
//
// TODO(§23): hash the read set, the sorted scan set, the canonical lowered
// configuration, the §11.1 environment variables, the absolute repo root,
// and the kernel, adapter, and toolchain versions. Drop reads under
// immutableRoots. A unit with uncacheable, unreadable, or a missing end
// record is not cached. Indirect helper occurrences are never cached (v3.9):
// they are rebuilt from current file records so a warm run equals a cold run.
func UnitKey(in HarvestKeyInputs) (string, error) {
	return "", stub.TODO("§23", "harvest cache key")
}
