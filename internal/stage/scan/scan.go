package scan

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/mask"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/maskmatch"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/masknorm"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/maskprefix"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/maskspec"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/diagnostics"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/scanset"
)

// compiledEntry is a directory entry with its compiled mask.
type compiledEntry struct {
	Entry config.DirectoryEntry
	Mask  mask.Mask
}

// Compute builds the scan set. configRelPaths
// are repo-relative config module files to keep out of the scan set;
// outputMasks are generator outputs treated likewise.
func Compute(root string, cfg *config.Config, configRelPaths, outputMasks []string) (*scanset.Result, error) {
	res := &scanset.Result{ConfigFiles: configRelPaths}
	var compiled []compiledEntry
	var walked []string
	var outMasks []mask.Mask
	for _, om := range outputMasks {
		m, err := mask.Compile(norm.NFC.String(om))
		if err != nil {
			return nil, &diagnostics.ToolError{ID: "backbone/config/invalid", Message: err.Error()}
		}
		outMasks = append(outMasks, m)
	}
	for _, e := range cfg.Directories {
		// A directory mask without "/" that contains a
		// wildcard is normalised to "**/<mask>" before matching
		// and ranking. Output masks are never normalised. All
		// paths are NFC on both sides of matching.
		mpath := masknorm.Normalize(e.Path)
		m, err := mask.Compile(mpath)
		if err != nil {
			return nil, &diagnostics.ToolError{ID: "backbone/config/invalid", Message: fmt.Sprintf("directory entry %q: %s", e.ID, err.Error())}
		}
		compiled = append(compiled, compiledEntry{Entry: e, Mask: m})
	}
	configSet := map[string]bool{}
	for _, p := range configRelPaths {
		configSet[norm.NFC.String(p)] = true
	}
	extByExt := map[string]string{}
	for lang, exts := range scanset.Extensions {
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
		// If a walk root or one of its ancestors below the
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
		if err := walkRoot(walkBase, rel, abs, configSet, outMasks, extByExt, compiled, &walked, res); err != nil {
			return nil, err
		}
	}
	sort.Strings(res.SymlinkEntries)
	res.SymlinkEntries = dedupeStrings(res.SymlinkEntries)
	// Dedupe walked paths across overlapping roots.
	seenWalked := map[string]bool{}
	for _, p := range walked {
		if !seenWalked[p] {
			seenWalked[p] = true
			res.Walked = append(res.Walked, p)
		}
	}
	sort.Strings(res.Walked)
	// Dedupe scanned files across overlapping roots (first wins).
	seenFiles := map[string]bool{}
	var files []scanset.ScannedFile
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
// (ignore entries never start a walk) plus, per root, the ids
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
// below base is a symlink.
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

func walkRoot(repoRoot, rootRel, rootAbs string, configSet map[string]bool, outMasks []mask.Mask, extByExt map[string]string, compiled []compiledEntry, walked *[]string, res *scanset.Result) error {
	stack := &ignoreStack{}
	// Pre-load .gitignore files from the repo root down to (but not
	// including) the walk root. Ancestor directories that
	// are themselves excluded contribute no .gitignore
	// opt-in clause), and patterns the opt-in disregards
	// below this walk root are dropped as they are loaded.
	if rootRel != "." {
		segs := strings.Split(rootRel, "/")
		for i := 0; i < len(segs); i++ {
			dirRel := strings.Join(segs[:i], "/") // "" for the repo root
			absDir := filepath.Join(repoRoot, filepath.FromSlash(dirRel))
			// Excluded ancestors contribute no .gitignore, but
			// still occupy their depth mark so deeper marks align.
			excluded := dirRel != "" && (alwaysExcluded(segs[i-1]) || stack.ignored(dirRel, true))
			mark := len(stack.rules)
			if !excluded {
				mark = stack.pushFiltered(dirRel, absDir, rootRel)
				if fileExists(filepath.Join(absDir, ".gitignore")) {
					*walked = append(*walked, joinedSlash(dirRel, ".gitignore"))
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
		// Every path is Unicode NFC.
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
				if alwaysExcluded(name) || stack.ignored(relSlash, true) {
					return filepath.SkipDir
				}
				if name == "vendor" {
					parent := filepath.Dir(p)
					if fileExists(filepath.Join(parent, "go.mod")) {
						// The go.mod probe is walked tier.
						if prel, perr := filepath.Rel(repoRoot, filepath.Join(parent, "go.mod")); perr == nil {
							*walked = append(*walked, filepath.ToSlash(prel))
						}
						return filepath.SkipDir
					}
				}
				// Entered directories are walked tier.
				*walked = append(*walked, relSlash)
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
		*walked = append(*walked, relSlash)
		lang := "other"
		if l, ok := extByExt[strings.ToLower(filepath.Ext(p))]; ok {
			lang = l
		}
		governing, ties := governingEntry(compiled, relSlash)
		for _, t := range ties {
			res.Ties = append(res.Ties, scanset.TieWarning{File: relSlash, A: t[0], B: t[1]})
		}
		// Rule 1: the scan set holds only files reached by a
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
			if maskmatch.Match(om, relSlash) {
				return nil
			}
		}
		sf := scanset.ScannedFile{Path: relSlash, Language: lang, AbsPath: p, EntryID: governing.Entry.ID}
		sf.Languages = routingLanguages(compiled, relSlash, lang)
		res.Files = append(res.Files, sf)
		return nil
	})
	return err
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// governingEntry picks the governing entry for the file: the
// maximum mask under the specificity tuple; equal tuples are broken by
// config order (later wins) and reported as ties.
func governingEntry(entries []compiledEntry, filePath string) (*compiledEntry, [][2]string) {
	type cand struct {
		e     *compiledEntry
		spec  maskspec.Specificity
		index int
	}
	var cands []cand
	for i := range entries {
		if maskprefix.Match(entries[i].Mask, filePath) {
			cands = append(cands, cand{&entries[i], maskspec.For(entries[i].Mask, filePath), i})
		}
	}
	if len(cands) == 0 {
		return nil, nil
	}
	specLess := func(a, b maskspec.Specificity) bool {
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
	// Descending: the most specific entry sorts first.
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
		if !maskprefix.Match(e.Mask, filePath) {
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
