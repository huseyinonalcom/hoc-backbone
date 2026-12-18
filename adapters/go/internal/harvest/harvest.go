// Package goharvest is the Go language adapter (§6.4–§6.6), linked into
// the kernel process (§6.4 MAY) and reused by the standalone
// backbone-adapter-go command. It loads scoped packages with go/packages
// under a fixed build context and reports declarations, references,
// imports, and diagnostics in adapter-protocol shapes.
package harvest

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/protocol"
)

// TrackedType declares signature tracking for one node type: every
// top-level function whose single result type matches Type becomes
// a constructor of NodeType (§6 signature tracking).
type TrackedType struct {
	Type     string
	NodeType string
}

// Settings is the §6.5 settings.trackedTypes list for Go: the flattened
// non-primitive node type leaves, in leaf-name order. Build context is
// fixed (§6.6); there are no explicit constructors or type-error modes.
type Settings struct {
	TrackedTypes []TrackedType
	// Overlays maps absolute file paths to unsaved buffer contents
	// (LSP file-local runs, §22.3). Nil in normal runs.
	Overlays map[string][]byte
	// Emit lists the repo-relative scope files to produce file
	// records for (§6.5). Nil or empty means the whole scope.
	// Harvest still checks every scoped file (emit independence);
	// only the returned file records are filtered.
	Emit []string
}

// FileInput is one scoped .go file.
type FileInput struct {
	Rel string // repo-relative slash path
	Abs string // absolute path
}

// Diagnostic is one broken-code diagnostic (§6.7).
type Diagnostic struct {
	ID     string
	File   string // repo-relative path, "" for document-level
	Range  *protocol.Range
	Syntax bool
	Detail string
}

// Result is a full harvest (§6.5 records, in-process form).
type Result struct {
	Files    []protocol.HarvestRecord // record == "file"
	Packages []protocol.HarvestRecord // record == "package"
	Units    []protocol.HarvestRecord // record == "unit"
	Imports  []protocol.Import
	Diags    []Diagnostic
	Adapter  protocol.Describe
	// Tracked echoes the settings trackedTypes list; declaration
	// tracked refs index into it.
	Tracked []TrackedType
	// Emit echoes the emit filter (repo-relative paths); nil = scope.
	Emit []string
}

// Records returns the full ordered NDJSON record sequence for the
// result (§6.5): packages sorted by path, units sorted by first
// member, files in emit order (Files is sorted by path and emit is a
// sorted subset), diagnostics sorted with file-less first, then one
// end record. File records carry their imports (§6.5).
func (r *Result) Records() []protocol.HarvestRecord {
	out := make([]protocol.HarvestRecord, 0, len(r.Packages)+len(r.Units)+len(r.Files)+len(r.Diags)+1)
	out = append(out, r.Packages...)
	out = append(out, r.Units...)
	byFileImports := map[string][]protocol.Import{}
	for _, imp := range r.Imports {
		byFileImports[imp.File] = append(byFileImports[imp.File], imp)
	}
	for _, f := range r.Files {
		rec := f
		if imps := byFileImports[f.Path]; len(imps) > 0 {
			rec.Imports = imps
		}
		out = append(out, rec)
	}
	diags := append([]Diagnostic(nil), r.Diags...)
	sort.SliceStable(diags, func(i, j int) bool { return diagLess(diags[i], diags[j]) })
	for _, d := range diags {
		rec := protocol.HarvestRecord{Record: "diagnostic", ID: d.ID, Syntax: d.Syntax, Detail: d.Detail, Range: d.Range}
		if d.File != "" {
			rec.Path = d.File
		}
		out = append(out, rec)
	}
	out = append(out, protocol.HarvestRecord{Record: "end", Files: len(r.Files)})
	return out
}

func diagLess(a, b Diagnostic) bool {
	if (a.File == "") != (b.File == "") {
		return a.File == ""
	}
	if a.File != b.File {
		return a.File < b.File
	}
	ar, br := diagRangeStart(a), diagRangeStart(b)
	if ar != br {
		return rangeStartLess(ar, br)
	}
	return a.ID < b.ID
}

func diagRangeStart(d Diagnostic) protocol.Pos {
	if d.Range == nil {
		return protocol.Pos{0, 0}
	}
	return d.Range.Start
}

// Harvest runs one §6.5 harvest over scope.
func Harvest(root string, scope []FileInput, st Settings) (*Result, error) {
	res := &Result{Adapter: Describe()}
	if len(scope) == 0 {
		return res, nil
	}
	loadDir := loaderDir(root, scope)
	cfg := &packages.Config{
		Mode:    packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedDeps | packages.NeedImports | packages.NeedModule,
		Dir:     loadDir,
		Tests:   true,
		Env:     buildEnv(root),
		Overlay: st.Overlays,
	}
	// Load by directory pattern, not per-file "file=" patterns: the
	// go/packages driver runs one `go list` per file= query (~0.3s
	// each), while directory patterns coalesce into one invocation
	// per package directory. Scope files no root covers (build-
	// excluded or otherwise missed) fall back to file= patterns.
	roots, err := packages.Load(cfg, loadPatterns(loadDir, scope)...)
	if err != nil {
		return nil, fmt.Errorf("go/packages load: %w", err)
	}
	if missing := uncoveredScopeFiles(roots, scope); len(missing) > 0 {
		pats := make([]string, len(missing))
		for i, f := range missing {
			pats[i] = "file=" + filepath.Clean(f.Abs)
		}
		if more, ferr := packages.Load(cfg, pats...); ferr == nil {
			roots = append(roots, more...)
		}
	}
	h := &harvester{
		root:           root,
		st:             st,
		scopeByAbs:     map[string]FileInput{},
		pkgByPath:      map[string]*packages.Package{},
		trackedByFunc:  map[string]int{},
		propsArgByFunc: map[string]int{},
		declRegistry:   map[string]*declWork{},
		memberIndex:    map[string]*declWork{},
	}
	for _, f := range scope {
		h.scopeByAbs[normPath(f.Abs)] = f
	}
	packages.Visit(roots, nil, func(p *packages.Package) {
		h.pkgByPath[p.PkgPath] = p
	})
	// Signature tracking (§7.5): every top-level function without a
	// receiver whose single result type matches a tracked type is a
	// tracked constructor of that entry's node type. The first matching
	// tracked type (settings order) wins.
	if len(st.TrackedTypes) > 0 {
		packages.Visit(roots, nil, func(p *packages.Package) {
			if p.Types == nil || p.Types.Scope() == nil {
				return
			}
			for _, name := range p.Types.Scope().Names() {
				fn, ok := p.Types.Scope().Lookup(name).(*types.Func)
				if !ok {
					continue
				}
				sig, ok := fn.Type().(*types.Signature)
				if !ok || sig.Recv() != nil || sig.Results().Len() != 1 {
					continue
				}
				res := sig.Results().At(0).Type()
				for i, tt := range st.TrackedTypes {
					if !trackedMatch(tt.Type, res) {
						continue
					}
					key := fn.Pkg().Path() + "\x00" + fn.Name()
					h.trackedByFunc[key] = i
					h.propsArgByFunc[key] = inferPropsArg(sig)
					break
				}
			}
		})
	}
	// Choose, per scoped file, the package variant to harvest from (§6.6).
	chosen := map[string]*packages.Package{} // abs file -> package
	for _, rootPkg := range roots {
		for _, syn := range rootPkg.Syntax {
			f := rootPkg.Fset.File(syn.Pos())
			if f == nil {
				continue
			}
			abs := normPath(f.Name())
			if _, scoped := h.scopeByAbs[abs]; !scoped {
				continue
			}
			if cur, ok := chosen[abs]; !ok || variantRank(rootPkg) < variantRank(cur) {
				chosen[abs] = rootPkg
			}
		}
	}
	h.collectLoadDiags(roots, chosen)
	res.Diags = append(res.Diags, h.loadDiags...)
	// Group chosen packages to harvest each file once. Phase 1 builds
	// declarations for every file so phase 2 can resolve cross-file
	// references to final declaration ids.
	byPkg := map[*packages.Package][]FileInput{}
	var pkgOrder []*packages.Package
	for abs, pkg := range chosen {
		if _, seen := byPkg[pkg]; !seen {
			pkgOrder = append(pkgOrder, pkg)
		}
		byPkg[pkg] = append(byPkg[pkg], h.scopeByAbs[abs])
	}
	sort.Slice(pkgOrder, func(i, j int) bool { return pkgOrder[i].PkgPath < pkgOrder[j].PkgPath })
	for _, pkg := range pkgOrder {
		files := byPkg[pkg]
		sort.Slice(files, func(i, j int) bool { return files[i].Rel < files[j].Rel })
		for _, sf := range files {
			h.buildFile(pkg, sf)
		}
	}
	for _, fs := range h.fileStates {
		res.Files = append(res.Files, h.finishFile(fs))
	}
	// Scoped files in no chosen variant were excluded by build constraints.
	for _, sf := range scope {
		if _, done := chosen[normPath(sf.Abs)]; done {
			continue
		}
		rec, diag := h.skippedFile(sf)
		res.Files = append(res.Files, rec)
		if diag != nil {
			res.Diags = append(res.Diags, *diag)
		}
	}
	// Package records: one per directory with harvested files (§6.5).
	res.Packages = h.packageRecords(chosen)
	// Unit records (§6.5, §23): one per chosen package variant, plus
	// one per build-constraint-skipped scoped file.
	res.Units = h.unitRecords(root, scope, chosen)
	// Emit filter (§6.5): file records only for emit files; file
	// diagnostics only for emit files (file-less always kept).
	// Request-level records (packages, units) are unaffected.
	res.Emit = st.Emit
	if st.Emit != nil {
		emitSet := map[string]bool{}
		for _, p := range st.Emit {
			emitSet[p] = true
		}
		filtered := res.Files[:0]
		for _, f := range res.Files {
			if emitSet[f.Path] {
				filtered = append(filtered, f)
			}
		}
		res.Files = filtered
		keptDiags := res.Diags[:0]
		for _, d := range res.Diags {
			if d.File == "" || emitSet[d.File] {
				keptDiags = append(keptDiags, d)
			}
		}
		res.Diags = keptDiags
	}
	// Imports gathered during per-file harvest are already in res via h.
	res.Imports = h.imports
	res.Tracked = st.TrackedTypes
	sort.Slice(res.Files, func(i, j int) bool { return res.Files[i].Path < res.Files[j].Path })
	sort.Slice(res.Packages, func(i, j int) bool { return res.Packages[i].Path < res.Packages[j].Path })
	sort.SliceStable(res.Imports, func(i, j int) bool {
		if res.Imports[i].File != res.Imports[j].File {
			return res.Imports[i].File < res.Imports[j].File
		}
		return rangeLess(res.Imports[i].Range, res.Imports[j].Range)
	})
	return res, nil
}

// loadPatterns returns one relative directory pattern per distinct
// scope directory, relative to the loader Dir.
func loadPatterns(loadDir string, scope []FileInput) []string {
	seen := map[string]bool{}
	var pats []string
	for _, f := range scope {
		d := filepath.Dir(filepath.Clean(f.Abs))
		if seen[d] {
			continue
		}
		seen[d] = true
		rel, err := filepath.Rel(loadDir, d)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			// Outside the loader tree (should not happen: loaderDir
			// is the scope's common directory); keep the file exact.
			pats = append(pats, "file="+filepath.Clean(f.Abs))
			continue
		}
		if rel == "." {
			pats = append(pats, ".")
		} else {
			pats = append(pats, "./"+filepath.ToSlash(rel))
		}
	}
	sort.Strings(pats)
	return pats
}

// uncoveredScopeFiles returns scope files present in no root
// package's syntax (any variant).
func uncoveredScopeFiles(roots []*packages.Package, scope []FileInput) []FileInput {
	covered := map[string]bool{}
	for _, rp := range roots {
		for _, syn := range rp.Syntax {
			f := rp.Fset.File(syn.Pos())
			if f != nil {
				covered[normPath(f.Name())] = true
			}
		}
	}
	var missing []FileInput
	for _, sf := range scope {
		if !covered[normPath(sf.Abs)] {
			missing = append(missing, sf)
		}
	}
	return missing
}

// loaderDir picks the packages.Load Dir. File patterns must agree
// with Dir on path case (go list treats a case-mismatched file as
// outside the module on Windows), and scan-produced Abs paths carry
// canonical on-disk case while the caller's root may not. The common
// directory of the scope itself always matches the patterns' case.
func loaderDir(root string, scope []FileInput) string {
	if len(scope) == 0 {
		return root
	}
	prefix := filepath.Clean(scope[0].Abs)
	for _, f := range scope[1:] {
		p := filepath.Clean(f.Abs)
		n := len(prefix)
		if len(p) < n {
			n = len(p)
		}
		i := 0
		for i < n && prefix[i] == p[i] {
			i++
		}
		prefix = prefix[:i]
		if prefix == "" {
			break
		}
	}
	dir := filepath.Dir(prefix)
	if dir == "" || dir == "." {
		return root
	}
	return dir
}

// trackedMatch reports whether a single-result type matches a tracked
// signature (§7.5): a bare name matches any package's type of that name
// (pointer or not); a qualified [*]path.Type matches exactly — the
// leading * is significant, so pointer-ness must agree.
func trackedMatch(sig string, res types.Type) bool {
	wantPtr := strings.HasPrefix(sig, "*")
	rest := strings.TrimPrefix(sig, "*")
	// Unwrap pointers and aliases alternately: an alias may sit
	// under a pointer (*Alias) or above one (Alias = *Thing).
	// An instantiated Named keeps its origin Object either way.
	base := res
	isPtr := false
	for {
		base = types.Unalias(base)
		ptr, ok := base.(*types.Pointer)
		if !ok {
			break
		}
		isPtr = true
		base = ptr.Elem()
	}
	named, ok := base.(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	if dot := strings.LastIndex(rest, "."); dot >= 0 {
		// Qualified form: <import path>.<TypeName>. The import path
		// need not contain a slash (e.g. time.Time, sig "*time.Time").
		if obj.Pkg() == nil || obj.Pkg().Path() != rest[:dot] || obj.Name() != rest[dot+1:] {
			return false
		}
		return isPtr == wantPtr
	}
	if obj.Name() != rest {
		return false
	}
	// Bare name: pointer or not (§7.5); an explicit * still requires
	// a pointer result.
	return !wantPtr || isPtr
}

// inferPropsArg returns the index of the first struct-typed
// parameter, or 0 when there is none.
func inferPropsArg(sig *types.Signature) int {
	params := sig.Params()
	for i := 0; i < params.Len(); i++ {
		t := params.At(i).Type()
		if _, ok := t.Underlying().(*types.Struct); ok {
			return i
		}
	}
	return 0
}

// normPath canonicalizes an absolute path for map keys: OS-cleaned,
// slash-separated, so scan-produced slash paths match loader-native
// backslash paths on Windows. Windows paths are case-insensitive
// (scan Abs via filepath.Abs gives G:\GitHub\..., the loader Dir form
// may give G:/github/...), so fold case there.
func normPath(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" {
		p = strings.ToLower(p)
	}
	return filepath.ToSlash(p)
}

func rangeLess(a, b protocol.Range) bool {
	if a.Start != b.Start {
		return a.Start[0] < b.Start[0] || (a.Start[0] == b.Start[0] && a.Start[1] < b.Start[1])
	}
	return a.End[0] < b.End[0] || (a.End[0] == b.End[0] && a.End[1] < b.End[1])
}

// variantRank prefers the [p.test] variant for internal files and the
// p_test variant for external test files (§6.6). Lower is better; the
// caller compares per file, and both variants contain regular files, so
// rank by ID shape: internal test variant (0) < plain (1) < external (2)
// < synthetic test main (3). External files exist only in the external
// variant, so rank only breaks ties on shared files.
func variantRank(p *packages.Package) int {
	if strings.HasSuffix(p.ID, ".test") && p.Name == "main" {
		return 3
	}
	if strings.Contains(p.ID, "_test [") {
		return 2
	}
	if strings.Contains(p.ID, " [") {
		return 0
	}
	return 1
}

func buildEnv(root string) []string {
	// Fixed build context (§6.6): linux/amd64, cgo off, no build tags.
	goos := "linux"
	goarch := "amd64"
	cgo := "0"
	env := []string{}
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch k {
		case "GOOS", "GOARCH", "CGO_ENABLED", "GOWORK", "GOFLAGS":
			continue
		}
		env = append(env, kv)
	}
	gowork := "off"
	if _, err := os.Stat(filepath.Join(root, "go.work")); err == nil {
		gowork = filepath.Join(root, "go.work")
	}
	flags := "-mod=readonly"
	env = append(env,
		"GOOS="+goos,
		"GOARCH="+goarch,
		"CGO_ENABLED="+cgo,
		"GOWORK="+gowork,
		"GOFLAGS="+flags,
		"GOPROXY=off",
	)
	return env
}

// Version is this adapter's release version. The root VERSION file
// is the source of truth; scripts/check-versions.mjs enforces it.
const Version = "0.0.1"

// Describe is this adapter's --describe document (§6.4).
func Describe() protocol.Describe {
	d := protocol.Describe{
		Adapter:        "backbone-adapter-go",
		AdapterVersion: Version,
		Protocol:       protocol.ProtocolVersion,
		Language:       "go",
	}
	if out, err := execGoVersion(); err == nil {
		d.Toolchain = out
	}
	d.ImmutableRoots = immutableRoots()
	return d
}

// immutableRoots lists directories whose contents are fixed by the
// toolchain version: GOROOT and the Go module cache (§6.4, §23).
func immutableRoots() []string {
	var roots []string
	if goroot := runtime.GOROOT(); goroot != "" {
		roots = append(roots, filepath.Clean(goroot))
	}
	modcache := os.Getenv("GOMODCACHE")
	if modcache == "" {
		gopath := os.Getenv("GOPATH")
		if gopath == "" {
			if home, err := os.UserHomeDir(); err == nil && home != "" {
				gopath = filepath.Join(home, "go")
			}
		}
		if gopath != "" {
			modcache = filepath.Join(gopath, "pkg", "mod")
		}
	}
	if modcache != "" {
		roots = append(roots, filepath.Clean(modcache))
	}
	return roots
}

type harvester struct {
	root          string
	st            Settings
	scopeByAbs    map[string]FileInput
	pkgByPath     map[string]*packages.Package
	imports       []protocol.Import
	loadDiags     []Diagnostic
	trackedByFunc  map[string]int // pkgPath\x00name -> settings trackedTypes index
	propsArgByFunc map[string]int // pkgPath\x00name -> inferred props argument index
	fileStates    []*fileState
	declRegistry  map[string]*declWork
	memberIndex   map[string]*declWork // container decl id + \x00 + full member name -> member
}

func execGoVersion() (*protocol.Toolchain, error) {
	out, err := goVersionOutput()
	if err != nil {
		return nil, err
	}
	fields := strings.Fields(out)
	if len(fields) < 3 {
		return nil, fmt.Errorf("unexpected go version output")
	}
	return &protocol.Toolchain{Name: "go", Version: fields[2]}, nil
}

func (h *harvester) collectLoadDiags(roots []*packages.Package, chosen map[string]*packages.Package) {
	seen := map[string]bool{}
	packages.Visit(roots, nil, func(p *packages.Package) {
		for _, e := range p.Errors {
			var id string
			syntax := false
			switch e.Kind {
			case packages.ParseError:
				id = "backbone/go/syntax"
				syntax = true
			case packages.ListError:
				id = "backbone/go/load"
			case packages.TypeError:
				// Semantic diagnostics are never emitted (§6.7).
				continue
			default:
				continue
			}
			key := id + "|" + e.Pos + "|" + e.Msg
			if seen[key] {
				continue
			}
			seen[key] = true
			d := Diagnostic{ID: id, Syntax: syntax, Detail: e.Msg}
			if e.Pos != "" {
				if rel, rng, ok := h.parseErrorPos(e.Pos); ok {
					d.File = rel
					d.Range = rng
				}
			}
			h.diag(d)
		}
	})
}

func (h *harvester) diag(d Diagnostic) {
	// Stored on the harvester during load collection; merged by caller
	// through loadDiags.
	h.loadDiags = append(h.loadDiags, d)
}

// parseErrorPos parses "file:line:col" (or "file:line") positions.
func (h *harvester) parseErrorPos(pos string) (string, *protocol.Range, bool) {
	parts := strings.Split(pos, ":")
	if len(parts) < 2 {
		return "", nil, false
	}
	abs := parts[0]
	// Windows drive letters contain a colon; rejoin if second field is not numeric.
	if _, err := strconv.Atoi(parts[1]); err != nil && len(parts) > 2 {
		abs = parts[0] + ":" + parts[1]
		parts = append([]string{abs}, parts[2:]...)
	}
	line, _ := strconv.Atoi(parts[1])
	col := 1
	if len(parts) > 2 {
		col, _ = strconv.Atoi(parts[2])
		if col < 1 {
			col = 1
		}
	}
	if line < 1 {
		line = 1
	}
	rel, err := filepath.Rel(h.root, abs)
	if err != nil || strings.HasPrefix(filepath.ToSlash(rel), "../") {
		return "", nil, false
	}
	rng := protocol.Range{Start: protocol.Pos{line, col}, End: protocol.Pos{line, col + 1}}
	return filepath.ToSlash(rel), &rng, true
}

func (h *harvester) packageRecords(chosen map[string]*packages.Package) []protocol.HarvestRecord {
	byDir := map[string]*packages.Package{}
	for abs, pkg := range chosen {
		rel := h.scopeByAbs[abs].Rel
		dir := pathDir(rel)
		if cur, ok := byDir[dir]; !ok || variantRank(pkg) < variantRank(cur) {
			byDir[dir] = pkg
		}
	}
	var out []protocol.HarvestRecord
	for dir, pkg := range byDir {
		out = append(out, protocol.HarvestRecord{
			Record:     "package",
			Path:       dir,
			ImportPath: pkg.PkgPath,
			Name:       pkg.Name,
		})
	}
	return out
}

func pathDir(p string) string {
	i := strings.LastIndex(p, "/")
	if i < 0 {
		return "."
	}
	return p[:i]
}

func (h *harvester) skippedFile(sf FileInput) (protocol.HarvestRecord, *Diagnostic) {
	content, err := os.ReadFile(sf.Abs)
	if err != nil {
		return protocol.HarvestRecord{Record: "file", Path: sf.Rel, ContentHash: "unreadable"},
			&Diagnostic{ID: "backbone/harvest/unreadable", File: sf.Rel, Syntax: true, Detail: err.Error()}
	}
	sum := sha256.Sum256(content)
	return protocol.HarvestRecord{
		Record:      "file",
		Path:        sf.Rel,
		ContentHash: "sha256:" + hex.EncodeToString(sum[:]),
		Generated:   isGenerated(content),
		Skipped:     "build-constraints",
	}, nil
}

func isGenerated(content []byte) bool {
	for _, line := range strings.Split(string(content), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "package ") || t == "package" {
			return false
		}
		if matched, _ := matchGeneratedLine(t); matched {
			return true
		}
	}
	return false
}

func matchGeneratedLine(line string) (bool, error) {
	// ^// Code generated .* DO NOT EDIT\.$
	if strings.HasPrefix(line, "// Code generated ") && strings.HasSuffix(line, " DO NOT EDIT.") {
		return true, nil
	}
	return false, nil
}

// --- per-file harvest state ---

type declWork struct {
	rec        protocol.AdapterDecl
	id         string // declaration id
	namePos    token.Pos
	endPos     token.Pos
	memberOf   string   // container var decl id for members
	valueExpr  ast.Expr // value expression for var classification / props
	spec       ast.Node // defining spec/func node
	trackedIdx int // -1 none, else settings trackedTypes index
	propsArg   int // inferred props argument index for a tracked call
}

type fileState struct {
	h          *harvester
	pkg        *packages.Package
	input      FileInput
	content    []byte
	file       *ast.File
	fset       *token.FileSet
	info       *types.Info
	decls      []*declWork
	byPos      map[token.Pos]*declWork
	byName     map[string]*declWork
	nameCounts map[string]int
	refs       []protocol.AdapterReference
	imports    []protocol.Import
	unreadable error
	// boundCandidates: func decl id -> candidate binding found in props
	boundCandidates map[string]boundCandidate
	refCounts       map[string]int // decl id -> occurrence count in file
}

type boundCandidate struct {
	ownerID string
	nested  []any // props path of innermost nested call (nil = top-level)
}

func (fs *fileState) rangeOf(pos, end token.Pos) protocol.Range {
	return rangeOf(fs.fset, fs.content, pos, end)
}

func rangeOf(fset *token.FileSet, content []byte, pos, end token.Pos) protocol.Range {
	f := fset.File(pos)
	start := posToLineCol(f, content, pos)
	endLC := posToLineCol(f, content, end)
	return protocol.Range{Start: start, End: endLC}
}

func posToLineCol(f *token.File, content []byte, pos token.Pos) protocol.Pos {
	line := f.Line(pos)
	colBytes := f.Offset(pos) - f.Offset(f.LineStart(line)) // bytes from line start
	// Count code points in content[f.Offset(lineStart) : lineStartOffset+colBytes]
	base := f.Offset(f.LineStart(line))
	end := base + colBytes
	if end > len(content) {
		end = len(content)
	}
	col := 1
	for _, r := range string(content[base:end]) {
		_ = r
		col++
	}
	return protocol.Pos{line, col}
}

func (fs *fileState) textOf(expr ast.Expr) (string, bool) {
	f := fs.fset.File(expr.Pos())
	if f == nil {
		return "", false
	}
	start := f.Offset(expr.Pos())
	end := f.Offset(expr.End())
	if start < 0 || end > len(fs.content) || start > end {
		return "", false
	}
	raw := string(fs.content[start:end])
	fields := strings.Fields(raw)
	text := strings.Join(fields, " ")
	truncated := false
	runes := []rune(text)
	if len(runes) > 256 {
		text = string(runes[:256])
		truncated = true
	}
	return text, truncated
}

func (fs *fileState) exprText_256(expr ast.Expr) (string, bool) { return fs.textOf(expr) }

// unitRecords builds one unit record per chosen package variant plus
// one per scoped file in no variant (build constraints) (§6.5, §23).
// Reads enumerate every file the variant's records depended on that
// this adapter can observe: the variant's and its transitive imports'
// Go files, their go.mod files, the root go.work probe, and listings
// of the directories involved. Reads made by the `go list` subprocess
// beyond those (toolchain internals) are not observable here; variants
// with load errors are marked uncacheable instead of claiming them.
func (h *harvester) unitRecords(root string, scope []FileInput, chosen map[string]*packages.Package) []protocol.HarvestRecord {
	type variant struct {
		pkg     *packages.Package
		members []string
	}
	byPkg := map[*packages.Package]*variant{}
	var variants []*variant
	for abs, pkg := range chosen {
		v, ok := byPkg[pkg]
		if !ok {
			v = &variant{pkg: pkg}
			byPkg[pkg] = v
			variants = append(variants, v)
		}
		v.members = append(v.members, h.scopeByAbs[abs].Rel)
	}
	var units []protocol.HarvestRecord
	readCache := map[string]*string{}
	readOf := func(abs string) protocol.Read {
		if v, ok := readCache[abs]; ok {
			return protocol.Read{Path: repoRel(root, abs), SHA256: v}
		}
		var hsum *string
		if b, err := os.ReadFile(abs); err == nil {
			s := "sha256:" + hashBytes(b)
			hsum = &s
		}
		readCache[abs] = hsum
		return protocol.Read{Path: repoRel(root, abs), SHA256: hsum}
	}
	dirReadOf := func(absDir string) protocol.Read {
		key := absDir + "/"
		if v, ok := readCache[key]; ok {
			return protocol.Read{Path: repoRelDir(root, absDir), SHA256: v}
		}
		var hsum *string
		if entries, err := os.ReadDir(absDir); err == nil {
			names := make([]string, 0, len(entries))
			for _, e := range entries {
				names = append(names, e.Name())
			}
			sort.Strings(names)
			s := "sha256:" + hashBytes([]byte(strings.Join(names, "\n")))
			hsum = &s
		}
		readCache[key] = hsum
		return protocol.Read{Path: repoRelDir(root, absDir), SHA256: hsum}
	}
	for _, v := range variants {
		sort.Strings(v.members)
		readsByPath := map[string]protocol.Read{}
		addFile := func(abs string) {
			if abs == "" {
				return
			}
			r := readOf(abs)
			readsByPath[r.Path] = r
		}
		addDir := func(absDir string) {
			r := dirReadOf(absDir)
			readsByPath[r.Path] = r
		}
		uncacheable := len(v.pkg.Errors) > 0
		seen := map[*packages.Package]bool{}
		var visit func(p *packages.Package)
		visit = func(p *packages.Package) {
			if p == nil || seen[p] {
				return
			}
			seen[p] = true
			absFiles := map[string]bool{}
			for _, f := range p.GoFiles {
				absFiles[f] = true
			}
			for _, f := range p.CompiledGoFiles {
				absFiles[f] = true
			}
			for f := range absFiles {
				addFile(f)
				addDir(filepath.Dir(f))
			}
			if p.Module != nil && p.Module.GoMod != "" {
				addFile(p.Module.GoMod)
			}
			if len(p.Errors) > 0 {
				uncacheable = true
			}
			for _, imp := range p.Imports {
				visit(imp)
			}
		}
		visit(v.pkg)
		// Root go.work probe (§6.6): present hash or null entry.
		{
			abs := filepath.Join(root, "go.work")
			r := readOf(abs)
			readsByPath[r.Path] = r
		}
		reads := make([]protocol.Read, 0, len(readsByPath))
		for _, r := range readsByPath {
			reads = append(reads, r)
		}
		sort.Slice(reads, func(i, j int) bool { return reads[i].Path < reads[j].Path })
		units = append(units, protocol.HarvestRecord{
			Record: "unit", Members: v.members, Reads: reads, Uncacheable: uncacheable,
		})
	}
	for _, sf := range scope {
		if _, done := chosen[normPath(sf.Abs)]; done {
			continue
		}
		r := readOf(sf.Abs)
		units = append(units, protocol.HarvestRecord{
			Record: "unit", Members: []string{sf.Rel}, Reads: []protocol.Read{r},
		})
	}
	sort.Slice(units, func(i, j int) bool {
		if len(units[i].Members) == 0 || len(units[j].Members) == 0 {
			return len(units[i].Members) < len(units[j].Members)
		}
		return units[i].Members[0] < units[j].Members[0]
	})
	return units
}

func hashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// repoRel returns the path relative to root (slash form) when abs is
// under root, else the absolute cleaned path (§23 read sets).
func repoRel(root, abs string) string {
	abs = filepath.Clean(abs)
	rel, err := filepath.Rel(filepath.Clean(root), abs)
	if err != nil || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || rel == ".." {
		return filepath.ToSlash(abs)
	}
	return filepath.ToSlash(rel)
}

func repoRelDir(root, absDir string) string {
	return repoRel(root, absDir) + "/"
}
