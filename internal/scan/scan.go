package scan

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/huseyinonalcom/hoc-backbone/internal/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/diagnostics"
	"github.com/huseyinonalcom/hoc-backbone/internal/mask"
)

// ScannedFile is one file in the scan set (§6.1).
type ScannedFile struct {
	Path     string // repo-relative slash path
	Language string // ts, go, dart, or "other" (by extension, §6.4)
	AbsPath  string // absolute filesystem path
	EntryID  string // governing directory entry ("" when none matches)
	// Languages are the routing groups for this file: the union of
	// languages declared by matching non-ignore entries, or the
	// extension language when no entry declares any. The kernel
	// hands filepaths grouped by these languages to the bridge;
	// the bridge routes each group to its payload.
	Languages []string
}

// TieWarning records two directory entries tied for one file (§13.7.2).
type TieWarning struct {
	File string
	A, B string // entry ids, sorted
}

// Result is the computed scan set plus walked-tier paths.
type Result struct {
	Files       []ScannedFile
	Walked      []string // repo-relative slash paths visited by walks
	Ties        []TieWarning
	// SymlinkEntries are entry ids whose walk root (or an ancestor
	// below the repo root) is a symlink; those entries walk nothing
	// (§6.1 directory-symlink warning).
	SymlinkEntries []string
	ConfigFiles    []string // repo-relative config module paths (rescan guard)

	compiled  []compiledEntry
	walkedSet []string
}

// compiledEntry is a directory entry with its compiled mask.
type compiledEntry struct {
	Entry config.DirectoryEntry
	Mask  mask.Mask
}

// Entry is the exported view of one compiled directory entry.
type Entry struct {
	Def config.DirectoryEntry
}

// Entries returns the compiled directory entries in config order.
func (r *Result) Entries() []Entry {
	out := make([]Entry, len(r.compiled))
	for i, c := range r.compiled {
		out[i] = Entry{Def: c.Entry}
	}
	return out
}

var defaultExtensions = map[string][]string{
	"ts":   {".ts", ".tsx", ".mts", ".cts"},
	"go":   {".go"},
	"dart": {".dart"},
}

// EnabledLanguages returns the fixed §6.4 language table: default
// extensions per language. A language is enabled exactly when the scan
// set contains a file with one of its extensions (§6.4); per-file
// language assignment uses this table.
func EnabledLanguages() map[string][]string {
	out := map[string][]string{}
	for name, exts := range defaultExtensions {
		out[name] = exts
	}
	return out
}

// Compute builds the scan set (§6.1-§6.3, §13.7 masks). configRelPaths
// are repo-relative config module files to keep out of the scan set;
// outputMasks are §20 generator outputs treated likewise.
func Compute(root string, cfg *config.Config, configRelPaths, outputMasks []string) (*Result, error) {
	res := &Result{ConfigFiles: configRelPaths}
	var outMasks []mask.Mask
	for _, om := range outputMasks {
		m, err := mask.Compile(norm.NFC.String(om))
		if err != nil {
			return nil, &diagnostics.ToolError{ID: "backbone/config/invalid", Message: err.Error()}
		}
		outMasks = append(outMasks, m)
	}
	for _, e := range cfg.Directories {
		// §13.7.1: a directory mask without "/" that contains a
		// wildcard is normalised to "**/<mask>" before matching
		// and ranking. Output masks are never normalised. All
		// paths are NFC (§1) on both sides of matching.
		mpath := mask.NormalizeDirectoryMask(e.Path)
		m, err := mask.Compile(mpath)
		if err != nil {
			return nil, &diagnostics.ToolError{ID: "backbone/config/invalid", Message: fmt.Sprintf("directory entry %q: %s", e.ID, err.Error())}
		}
		res.compiled = append(res.compiled, compiledEntry{Entry: e, Mask: m})
	}
	configSet := map[string]bool{}
	for _, p := range configRelPaths {
		configSet[norm.NFC.String(p)] = true
	}
	extByExt := map[string]string{}
	for lang, exts := range EnabledLanguages() {
		for _, e := range exts {
			extByExt[e] = lang
		}
	}

	walkBase := root
	if real, err := filepath.EvalSymlinks(root); err == nil {
		walkBase = real
	}
	roots, byRoot := walkRoots(cfg.Directories)
	for _, rel := range roots {
		if rel == ".backbone" || strings.HasPrefix(rel, ".backbone/") {
			return nil, &diagnostics.ToolError{ID: "backbone/config/directories-invalid", Message: "walk root " + rel + " is at or below .backbone"}
		}
		// §6.1: if a walk root or one of its ancestors below the
		// repo root is a symlink, the entry walks nothing and the
		// kernel reports backbone/config/directory-symlink.
		if hasSymlinkComponent(walkBase, rel) {
			res.SymlinkEntries = append(res.SymlinkEntries, byRoot[rel]...)
			continue
		}
		abs := filepath.Join(walkBase, filepath.FromSlash(rel))
		if info, err := os.Stat(abs); err != nil || !info.IsDir() {
			continue
		}
		if err := walkRoot(walkBase, rel, abs, configSet, outMasks, extByExt, res); err != nil {
			return nil, err
		}
	}
	sort.Strings(res.SymlinkEntries)
	res.SymlinkEntries = dedupeStrings(res.SymlinkEntries)
	// Dedupe walked paths across overlapping roots.
	seenWalked := map[string]bool{}
	for _, p := range res.walkedSet {
		if !seenWalked[p] {
			seenWalked[p] = true
			res.Walked = append(res.Walked, p)
		}
	}
	sort.Strings(res.Walked)
	// Dedupe scanned files across overlapping roots (first wins).
	seenFiles := map[string]bool{}
	var files []ScannedFile
	for _, f := range res.Files {
		if !seenFiles[f.Path] {
			seenFiles[f.Path] = true
			files = append(files, f)
		}
	}
	res.Files = files
	sort.Slice(res.Files, func(i, j int) bool { return res.Files[i].Path < res.Files[j].Path })
	return res, nil
}

// walkRoots returns the union walk roots of all non-ignore entries
// (ignore entries never start a walk, §13.7) plus, per root, the ids
// of the entries that contributed it.
func walkRoots(entries []config.DirectoryEntry) ([]string, map[string][]string) {
	byRoot := map[string][]string{}
	for _, e := range entries {
		if e.Ignore {
			continue
		}
		segs := strings.Split(e.Path, "/")
		var lead []string
		for _, s := range segs {
			if strings.Contains(s, "*") {
				break
			}
			lead = append(lead, s)
		}
		root := strings.Join(lead, "/")
		if root == "" {
			root = "."
		}
		byRoot[root] = append(byRoot[root], e.ID)
	}
	roots := make([]string, 0, len(byRoot))
	for r := range byRoot {
		roots = append(roots, r)
	}
	sort.Strings(roots)
	return roots, byRoot
}

// hasSymlinkComponent reports whether rel or any ancestor of rel
// below base is a symlink (§6.1).
func hasSymlinkComponent(base, rel string) bool {
	if rel == "." || rel == "" {
		return false
	}
	segs := strings.Split(rel, "/")
	prefix := ""
	for _, s := range segs {
		if prefix == "" {
			prefix = s
		} else {
			prefix = prefix + "/" + s
		}
		info, err := os.Lstat(filepath.Join(base, filepath.FromSlash(prefix)))
		if err != nil {
			return false
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return true
		}
	}
	return false
}

func dedupeStrings(in []string) []string {
	if len(in) < 2 {
		return in
	}
	out := in[:1]
	for _, s := range in[1:] {
		if s != out[len(out)-1] {
			out = append(out, s)
		}
	}
	return out
}

func walkRoot(repoRoot, rootRel, rootAbs string, configSet map[string]bool, outMasks []mask.Mask, extByExt map[string]string, res *Result) error {
	stack := &ignoreStack{}
	// Pre-load .gitignore files from the repo root down to (but not
	// including) the walk root (§6.3). Ancestor directories that
	// are themselves excluded contribute no .gitignore (§6.3
	// opt-in clause), and patterns the §6.2 opt-in disregards
	// below this walk root are dropped as they are loaded.
	if rootRel != "." {
		segs := strings.Split(rootRel, "/")
		for i := 0; i < len(segs); i++ {
			dirRel := strings.Join(segs[:i], "/") // "" for the repo root
			absDir := filepath.Join(repoRoot, filepath.FromSlash(dirRel))
			// Excluded ancestors contribute no .gitignore, but
			// still occupy their depth mark so deeper marks align.
			excluded := dirRel != "" && (AlwaysExcluded(segs[i-1]) || stack.ignored(dirRel, true))
			mark := len(stack.rules)
			if !excluded {
				mark = stack.pushFiltered(dirRel, absDir, rootRel)
				if fileExists(filepath.Join(absDir, ".gitignore")) {
					res.walkedSet = append(res.walkedSet, joinedSlash(dirRel, ".gitignore"))
				}
			}
			stack.marks = append(stack.marks, mark)
		}
	}
	err := filepath.WalkDir(rootAbs, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable entries surface via harvest diagnostics later
		}
		rel, rerr := filepath.Rel(repoRoot, p)
		if rerr != nil {
			return nil
		}
		// §1: every path is Unicode NFC.
		relSlash := norm.NFC.String(filepath.ToSlash(rel))
		name := d.Name()
		isDir := d.IsDir()
		if d.Type()&os.ModeSymlink != 0 {
			if isDir {
				return filepath.SkipDir
			}
			return nil
		}
		if isDir {
			if p != rootAbs {
				if AlwaysExcluded(name) || stack.ignored(relSlash, true) {
					return filepath.SkipDir
				}
				if name == "vendor" {
					parent := filepath.Dir(p)
					if fileExists(filepath.Join(parent, "go.mod")) {
						// The go.mod probe is walked tier (§6.1).
						if prel, perr := filepath.Rel(repoRoot, filepath.Join(parent, "go.mod")); perr == nil {
							res.walkedSet = append(res.walkedSet, filepath.ToSlash(prel))
						}
						return filepath.SkipDir
					}
				}
				// Entered directories are walked tier (§6.1).
				res.walkedSet = append(res.walkedSet, relSlash)
			}
			stackRel := relSlash
			if stackRel == "." {
				stackRel = ""
			}
			stack.enter(p, stackRel)
			return nil
		}
		// Regular file.
		if stack.ignored(relSlash, false) {
			return nil
		}
		res.walkedSet = append(res.walkedSet, relSlash)
		lang := "other"
		if l, ok := extByExt[strings.ToLower(filepath.Ext(p))]; ok {
			lang = l
		}
		governing, ties := governingEntry(res.compiled, relSlash)
		for _, t := range ties {
			res.Ties = append(res.Ties, TieWarning{File: relSlash, A: t[0], B: t[1]})
		}
		// §6.1 rule 1: the scan set holds only files reached by a
		// non-ignore entry whose mask matches. With no governing
		// entry the file is walked tier only; an ignore governing
		// entry removes it by rule 2. (Rules 2–3 removals stay in
		// the walked tier, added above.)
		if governing == nil || governing.Entry.Ignore {
			return nil
		}
		if configSet[relSlash] {
			return nil
		}
		for _, om := range outMasks {
			if om.Match(relSlash) {
				return nil
			}
		}
		sf := ScannedFile{Path: relSlash, Language: lang, AbsPath: p, EntryID: governing.Entry.ID}
		sf.Languages = routingLanguages(res.compiled, relSlash, lang)
		res.Files = append(res.Files, sf)
		return nil
	})
	return err
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// governingEntry picks the governing entry for the file (§13.7.2): the
// maximum mask under the specificity tuple; equal tuples are broken by
// config order (later wins) and reported as ties.
func governingEntry(entries []compiledEntry, filePath string) (*compiledEntry, [][2]string) {
	type cand struct {
		e     *compiledEntry
		spec  mask.Specificity
		index int
	}
	var cands []cand
	for i := range entries {
		if entries[i].Mask.PrefixMatch(filePath) {
			cands = append(cands, cand{&entries[i], entries[i].Mask.SpecificityFor(filePath), i})
		}
	}
	if len(cands) == 0 {
		return nil, nil
	}
	specLess := func(a, b mask.Specificity) bool {
		if a.LiteralSegments != b.LiteralSegments {
			return a.LiteralSegments < b.LiteralSegments
		}
		if a.LastSegmentKind != b.LastSegmentKind {
			return a.LastSegmentKind < b.LastSegmentKind
		}
		if a.AnchoredDepth != b.AnchoredDepth {
			return a.AnchoredDepth < b.AnchoredDepth
		}
		if a.LiteralChars != b.LiteralChars {
			return a.LiteralChars < b.LiteralChars
		}
		if a.WildcardCount != b.WildcardCount {
			return a.WildcardCount > b.WildcardCount // fewer wins
		}
		return false
	}
	// Descending: the most specific entry sorts first (§13.7.2).
	sort.Slice(cands, func(i, j int) bool {
		if specLess(cands[j].spec, cands[i].spec) {
			return true
		}
		if specLess(cands[i].spec, cands[j].spec) {
			return false
		}
		return cands[i].index > cands[j].index // later entry wins
	})
	best := cands[0]
	var ties [][2]string
	for _, c := range cands[1:] {
		if !specLess(best.spec, c.spec) && !specLess(c.spec, best.spec) {
			ids := []string{best.e.Entry.ID, c.e.Entry.ID}
			sort.Strings(ids)
			ties = append(ties, [2]string{ids[0], ids[1]})
		}
	}
	return best.e, ties
}

// routingLanguages computes the bridge routing groups for one
// scanned file: the union of languages declared by matching
// non-ignore entries, falling back to the extension language when
// no matching entry declares any.
func routingLanguages(entries []compiledEntry, filePath, extLang string) []string {
	seen := map[string]bool{}
	var out []string
	for i := range entries {
		e := &entries[i]
		if e.Entry.Ignore {
			continue
		}
		if !e.Mask.PrefixMatch(filePath) {
			continue
		}
		for _, l := range e.Entry.Languages {
			if l != "" && !seen[l] {
				seen[l] = true
				out = append(out, l)
			}
		}
	}
	if len(out) == 0 {
		if extLang != "other" {
			return []string{extLang}
		}
		return nil
	}
	sort.Strings(out)
	return out
}

func joinedSlash(dir, name string) string {
	if dir == "" {
		return name
	}
	return dir + "/" + name
}

// DirOf returns the slash directory of a path ("." for root files).
func DirOf(p string) string {
	d := path.Dir(p)
	return d
}
