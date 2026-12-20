package harvest

// The harvest cache: deleting .backbone/cache/ must not change outputs.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/atomicwrite"
)

// harvestKeyInputs are the inputs of a unit cache key.
type harvestKeyInputs struct {
	ReadSet []cacheRead
	// ScanSet is the scanned files; the key covers only whether each
	// read file is scanned, so unrelated scan changes keep the key.
	ScanSet        []string
	LoweredConfig  []byte
	Env            []string
	RepoRoot       string
	KernelVersion  string
	AdapterVersion string
	// AdapterBuild identifies the adapter payload (a hash from the
	// bridge), so a rebuild at the same version misses the cache.
	AdapterBuild     string
	ToolchainVersion string
	// ImmutableRoots are absolute directories whose contents are
	// fixed by version; reads below them leave the read set.
	ImmutableRoots []string
}

// cacheRead is one read-set entry. SHA256 is nil when the path was absent.
// A directory path ends in / and is hashed over sorted entry names.
type cacheRead struct {
	Path   string
	SHA256 *string
}

// keyMaterial is the canonical key input document.
type keyMaterial struct {
	Reads            []cacheRead `json:"reads"`
	Scanned          []string    `json:"scanned"`
	LoweredConfig    string      `json:"loweredConfig"`
	Env              []string    `json:"env"`
	RepoRoot         string      `json:"repoRoot"`
	KernelVersion    string      `json:"kernelVersion"`
	AdapterVersion   string      `json:"adapterVersion"`
	AdapterBuild     string      `json:"adapterBuild,omitempty"`
	ToolchainVersion string      `json:"toolchainVersion"`
}

// unitKey is the SHA-256 harvest-cache key: the read set with
// immutableRoots dropped, which of the read files are scanned, the canonical lowered
// configuration, the environment, the absolute repo root, and
// the kernel, adapter, and toolchain versions, and the adapter build.
func unitKey(in harvestKeyInputs) (string, error) {
	reads := make([]cacheRead, 0, len(in.ReadSet))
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
	inScan := make(map[string]bool, len(in.ScanSet))
	for _, p := range in.ScanSet {
		inScan[p] = true
	}
	scanned := []string{}
	for _, r := range reads {
		if inScan[r.Path] {
			scanned = append(scanned, r.Path)
		}
	}
	env := append([]string(nil), in.Env...)
	sort.Strings(env)
	mat := keyMaterial{
		Reads:            reads,
		Scanned:          scanned,
		LoweredConfig:    string(in.LoweredConfig),
		Env:              env,
		RepoRoot:         in.RepoRoot,
		KernelVersion:    in.KernelVersion,
		AdapterVersion:   in.AdapterVersion,
		AdapterBuild:     in.AdapterBuild,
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

// cacheEntryPath is the on-disk file for one cache key.
func cacheEntryPath(cacheDir, key string) string {
	return filepath.Join(cacheDir, key+".json")
}

// cacheMaxAge is how long an entry no run has used survives pruning.
const cacheMaxAge = 7 * 24 * time.Hour

// cacheTouchAfter limits how often a used entry's mtime is refreshed.
const cacheTouchAfter = 24 * time.Hour

// loadCacheEntry reads a cache entry and marks it used. ok is false when
// absent or unreadable.
func loadCacheEntry(cacheDir, key string) (data []byte, ok bool) {
	p := cacheEntryPath(cacheDir, key)
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, false
	}
	if st, err := os.Stat(p); err == nil && time.Since(st.ModTime()) > cacheTouchAfter {
		now := time.Now()
		_ = os.Chtimes(p, now, now)
	}
	return b, true
}

// pruneCache deletes every file in cacheDir that no run has written or
// loaded for cacheMaxAge.
func pruneCache(cacheDir string, now time.Time) {
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if info, err := e.Info(); err == nil && now.Sub(info.ModTime()) > cacheMaxAge {
			_ = os.Remove(filepath.Join(cacheDir, e.Name()))
		}
	}
}

// saveCacheEntry writes a cache entry atomically (temp file + rename).
func saveCacheEntry(cacheDir, key string, data []byte) error {
	return atomicwrite.Write(cacheEntryPath(cacheDir, key), data)
}
