// Package cache is the harvest cache (§23).
// Deleting .backbone/cache/ must not change outputs.
package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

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
	// ImmutableRoots are absolute directories whose contents are
	// fixed by version; reads below them leave the read set (§23).
	ImmutableRoots []string
}

// Read is one read-set entry. SHA256 is nil when the path was absent.
// A directory path ends in / and is hashed over sorted entry names.
type Read struct {
	Path   string
	SHA256 *string
}

// keyMaterial is the canonical key input document.
type keyMaterial struct {
	Reads            []Read   `json:"reads"`
	ScanSet          []string `json:"scanSet"`
	LoweredConfig    string   `json:"loweredConfig"`
	Env              []string `json:"env"`
	RepoRoot         string   `json:"repoRoot"`
	KernelVersion    string   `json:"kernelVersion"`
	AdapterVersion   string   `json:"adapterVersion"`
	ToolchainVersion string   `json:"toolchainVersion"`
}

// UnitKey is the SHA-256 harvest-cache key (§23): the read set with
// immutableRoots dropped, the sorted scan set, the canonical lowered
// configuration, the §11.1 environment, the absolute repo root, and
// the kernel, adapter, and toolchain versions.
func UnitKey(in HarvestKeyInputs) (string, error) {
	reads := make([]Read, 0, len(in.ReadSet))
	seen := map[string]bool{}
	for _, r := range in.ReadSet {
		if underImmutableRoots(r.Path, in.RepoRoot, in.ImmutableRoots) {
			continue
		}
		if seen[r.Path] {
			continue
		}
		seen[r.Path] = true
		reads = append(reads, r)
	}
	sort.Slice(reads, func(i, j int) bool { return reads[i].Path < reads[j].Path })
	scanSet := append([]string(nil), in.ScanSet...)
	sort.Strings(scanSet)
	env := append([]string(nil), in.Env...)
	sort.Strings(env)
	mat := keyMaterial{
		Reads:            reads,
		ScanSet:          scanSet,
		LoweredConfig:    string(in.LoweredConfig),
		Env:              env,
		RepoRoot:         in.RepoRoot,
		KernelVersion:    in.KernelVersion,
		AdapterVersion:   in.AdapterVersion,
		ToolchainVersion: in.ToolchainVersion,
	}
	b, err := json.Marshal(mat)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

func underImmutableRoots(p, repoRoot string, roots []string) bool {
	if len(roots) == 0 {
		return false
	}
	abs := p
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(repoRoot, filepath.FromSlash(strings.TrimSuffix(p, "/")))
	}
	abs = filepath.Clean(abs)
	for _, root := range roots {
		root = filepath.Clean(root)
		if abs == root || strings.HasPrefix(abs, root+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// EntryDir is the on-disk directory for one cache key.
func EntryDir(cacheDir, key string) string {
	return filepath.Join(cacheDir, key+".json")
}

// LoadEntry reads a cache entry. ok is false when absent or unreadable.
func LoadEntry(cacheDir, key string) (data []byte, ok bool) {
	b, err := os.ReadFile(EntryDir(cacheDir, key))
	if err != nil {
		return nil, false
	}
	return b, true
}

// SaveEntry writes a cache entry atomically (temp file + rename).
func SaveEntry(cacheDir, key string, data []byte) error {
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(cacheDir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, EntryDir(cacheDir, key))
}
