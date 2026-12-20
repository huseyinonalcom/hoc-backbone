// Package scanset holds the scan set: the files a run harvests and
// the paths its walks visited.
package scanset

// Extensions is the fixed language table: default extensions per
// language. A language is enabled exactly when the scan set contains a
// file with one of its extensions. Read-only.
var Extensions = map[string][]string{
	"ts":   {".ts", ".tsx", ".mts", ".cts"},
	"go":   {".go"},
	"dart": {".dart"},
}

// ScannedFile is one file in the scan set.
type ScannedFile struct {
	Path     string // repo-relative slash path
	Language string // ts, go, dart, or "other" (by extension)
	AbsPath  string // absolute filesystem path
	EntryID  string // governing directory entry ("" when none matches)
	// Languages are the routing groups for this file: the union of
	// languages declared by matching non-ignore entries, or the
	// extension language when no entry declares any. The kernel
	// hands filepaths grouped by these languages to the bridge;
	// the bridge routes each group to its payload.
	Languages []string
}

// TieWarning records two directory entries tied for one file.
type TieWarning struct {
	File string
	A, B string // entry ids, sorted
}

// Result is the computed scan set plus walked-tier paths.
type Result struct {
	Files  []ScannedFile
	Walked []string // repo-relative slash paths visited by walks
	Ties   []TieWarning
	// SymlinkEntries are entry ids whose walk root (or an ancestor
	// below the repo root) is a symlink; those entries walk nothing.
	SymlinkEntries []string
	ConfigFiles    []string // repo-relative config module paths (rescan guard)
}
