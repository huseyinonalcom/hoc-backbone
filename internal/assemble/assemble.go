// Package assemble is S2 node/edge assembly (§7–§10): it turns scan and
// harvest records into the IR document (derived facts are S3, §12).
package assemble

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/huseyinonalcom/hoc-backbone/internal/adapterclient"
	"github.com/huseyinonalcom/hoc-backbone/internal/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/ir"
	"github.com/huseyinonalcom/hoc-backbone/internal/scan"
	"github.com/huseyinonalcom/hoc-backbone/internal/selector"
)

// ConfigWarning is a §15.6 config diagnostic produced outside lowering.
type ConfigWarning struct {
	ID      string
	Key     string
	Kind    string // target kind override ("adapter"); "" = "config"
	Message string
	Detail  string
}

// Input is everything assembly needs.
type Input struct {
	Root       string
	Config     *config.Config
	ConfigHash string
	Scan       *scan.Result
	Meta       ir.Meta
	// Records is the generic per-language harvest record set (§6.5)
	// from adapter transport.
	Records []adapterclient.HarvestRecord
	// TrackedTypes lists node types by trackedTypes index (the order
	// sent to adapters).
	TrackedTypes []string
	// AdapterMissing maps a language to its unsupported kind
	// ("adapter-missing") when no usable adapter ran for it; the
	// lifecycle emits the §6.4 warning.
	AdapterMissing map[string]string
	// CrashedLangs marks languages whose adapter crashed or violated
	// the protocol; their emit files without records get kernel
	// error entries (§6.4).
	CrashedLangs map[string]bool
}

// Result is the assembled document plus assembly warnings.
type Result struct {
	IR       *ir.IR
	Warnings []ConfigWarning
}

// Build assembles the IR document (§11).
func Build(in Input) (*Result, error) {
	a := &assembler{
		cfg:             in.Config,
		scan:            in.Scan,
		in:              in,
		files:           map[string]*fileWork{},
		nodesByDeclID:   map[string]*nodeWork{},
		declNodeID:      map[string]string{},
		ctorBased:       map[*nodeWork]bool{},
		nodeTypes:       in.Config.NodeTypes,
		selectors:       map[string][]selector.Selector{},
		primitiveByDecl: map[string]*nodeWork{},
		nodeByID:        map[string]*nodeWork{},
	}
	if a.nodeTypes == nil {
		a.nodeTypes = map[string]config.NodeTypeLeaf{}
	}
	a.buildFiles(in)
	a.buildNodes()
	a.buildDeclaredEdges()
	a.buildObservedEdges()
	a.finalizeNodes()
	a.finish(in)
	return &Result{IR: a.doc, Warnings: a.warnings}, nil
}

type assembler struct {
	cfg  *config.Config
	scan *scan.Result
	in   Input
	doc  *ir.IR

	// recFiles are the file records in scope order.
	recFiles []*adapterclient.HarvestRecord
	imports  []ir.Import

	files         map[string]*fileWork
	nodesByDeclID map[string]*nodeWork
	declNodeID    map[string]string  // decl id -> node id
	ctorBased     map[*nodeWork]bool // constructor-based nodes

	nodes      []*nodeWork
	edges      []*edgeWork
	edgesByKey map[string]*edgeWork
	warnings   []ConfigWarning
	nodeTypes  map[string]config.NodeTypeLeaf

	nestedPatches   []nestedExprPatch
	selectors       map[string][]selector.Selector
	primitiveByDecl map[string]*nodeWork
	nodeByID        map[string]*nodeWork
}

type fileWork struct {
	entry ir.FileEntry
	decls []*declWork
}

type declWork struct {
	decl   ir.Declaration
	record *adapterclient.AdapterDecl
	file   string
	lang   string
}

type nodeWork struct {
	node        *ir.Node
	constructor bool // tracked-call node (vs primitive node)
	declID      string // top-level declaration id ("" for nested)
	sortName    string
	parent      *nodeWork // containing node (nested only)
	parentSegs  []any     // props path within parent (nested only)
	propRanges  []propRange
	file        string
}

type edgeWork struct {
	from, to, kind string
	unresolved     bool
	sources        map[string]bool
	locations      []ir.Location
}

func (a *assembler) buildFiles(in Input) {
	harvestByPath := map[string]*adapterclient.HarvestRecord{}
	for i := range in.Records {
		if in.Records[i].Record == "file" {
			rec := &in.Records[i]
			harvestByPath[rec.Path] = rec
			a.recFiles = append(a.recFiles, rec)
		}
	}
	a.doc = &ir.IR{
		IRVersion:  ir.IRVersion,
		ConfigHash: in.ConfigHash,
		Meta:       in.Meta,
	}
	enabled := scan.EnabledLanguages()
	adapterWarned := map[string]bool{}
	for _, sf := range a.scan.Files {
		fw := &fileWork{}
		fw.entry.Path = sf.Path
		fw.entry.Language = sf.Language
		if rec := harvestByPath[sf.Path]; rec != nil {
			fw.entry.ContentHash = rec.ContentHash
			fw.entry.Generated = rec.Generated
			fw.entry.Skipped = rec.Skipped
			for _, u := range rec.Unsupported {
				fw.entry.Unsupported = append(fw.entry.Unsupported, u)
			}
			for _, d := range rec.Declarations {
				dw := &declWork{
					decl: ir.Declaration{
						ID:        ir.DeclID(sf.Path, d.Name),
						Name:      d.Name,
						Primitive: d.Primitive,
						Exported:  d.Exported,
						Range:     d.Range,
					},
					record: &d,
					file:   sf.Path,
					lang:   sf.Language,
				}
				if d.Member {
					dw.decl.Member = true
				}
				if d.Container != "" {
					dw.decl.Container = d.Container
				}
				if d.Component {
					dw.decl.Component = true
				}
				fw.decls = append(fw.decls, dw)
				fw.entry.Declarations = append(fw.entry.Declarations, dw.decl)
			}
			for _, imp := range rec.Imports {
				if imp.File == "" {
					imp.File = sf.Path
				}
				a.imports = append(a.imports, imp)
			}
		} else if kind, missing := in.AdapterMissing[sf.Language]; missing {
			fw.entry.ContentHash = a.hashFile(sf)
			fw.entry.Unsupported = []ir.Unsupported{{Kind: kind}}
			a.checkKernelFile(sf, fw, enabled)
		} else if in.CrashedLangs[sf.Language] {
			fw.entry.ContentHash = a.hashFile(sf)
			fw.entry.Unsupported = []ir.Unsupported{{Kind: "adapter-missing"}}
			a.checkKernelFile(sf, fw, enabled)
			fw.entry.Errors = append(fw.entry.Errors, ir.ErrorEntry{
				Class: "kernel", ID: "backbone/adapter/crash",
			})
		} else {
			switch sf.Language {
			case "go", "ts", "dart":
				fw.entry.ContentHash = a.hashFile(sf)
				fw.entry.Unsupported = []ir.Unsupported{{Kind: "adapter-missing"}}
				a.warnAdapterMissing(sf.Language, adapterWarned)
				a.checkKernelFile(sf, fw, enabled)
			default: // other
				fw.entry.ContentHash = a.hashFile(sf)
				a.checkKernelFile(sf, fw, enabled)
			}
		}
		a.files[sf.Path] = fw
	}
	// Harvest diagnostics -> file errors / doc errors.
	for _, rec := range in.Records {
		if rec.Record != "diagnostic" {
			continue
		}
		a.addRecordDiag(rec)
	}
	// Directory-tie warnings (§13.7.2).
	for _, tie := range a.scan.Ties {
		key := tie.A + "|" + tie.B
		a.warnings = append(a.warnings, ConfigWarning{
			ID:      "backbone/config/directories-tie",
			Key:     key,
			Message: fmt.Sprintf("directory entries %s and %s tie for %s; %s wins", tie.A, tie.B, tie.File, tie.A),
			Detail:  key,
		})
	}
	// Directory-symlink warnings (§6.1): entries whose walk root
	// or an ancestor below the repo root is a symlink walk nothing.
	for _, id := range a.scan.SymlinkEntries {
		a.warnings = append(a.warnings, ConfigWarning{
			ID:      "backbone/config/directory-symlink",
			Key:     id,
			Message: fmt.Sprintf("directory entry %s has a symlinked walk root; it walks nothing", id),
			Detail:  id,
		})
	}
}

func (a *assembler) warnAdapterMissing(lang string, warned map[string]bool) {
	if warned[lang] {
		return
	}
	warned[lang] = true
	a.warnings = append(a.warnings, ConfigWarning{
		ID:      "backbone/adapter/missing",
		Key:     lang,
		Kind:    "adapter",
		Message: fmt.Sprintf("no adapter for language %q; its files are unsupported", lang),
		Detail:  lang,
	})
}

func (a *assembler) hashFile(sf scan.ScannedFile) string {
	content, err := os.ReadFile(sf.AbsPath)
	if err != nil {
		return "unreadable"
	}
	sum := sha256.Sum256(content)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// checkKernelFile applies the kernel-side §15.3 checks for files
// no adapter harvested: an unreadable file gets the
// backbone/harvest/unreadable entry (and contentHash "unreadable"),
// and a file of an enabled language that is not valid UTF-8 gets
// the same entry with syntax: true (hashed normally).
func (a *assembler) checkKernelFile(sf scan.ScannedFile, fw *fileWork, enabled map[string][]string) {
	content, err := os.ReadFile(sf.AbsPath)
	if err != nil {
		fw.entry.ContentHash = "unreadable"
		fw.entry.Errors = append(fw.entry.Errors, ir.ErrorEntry{
			Class: "code", ID: "backbone/harvest/unreadable", Syntax: true, Detail: err.Error(),
		})
		return
	}
	if _, on := enabled[sf.Language]; on && !utf8.Valid(content) {
		fw.entry.Errors = append(fw.entry.Errors, ir.ErrorEntry{
			Class: "code", ID: "backbone/harvest/unreadable", Syntax: true, Detail: "file is not valid UTF-8",
		})
	}
}

func (a *assembler) addRecordDiag(rec adapterclient.HarvestRecord) {
	entry := ir.ErrorEntry{Class: "code", ID: rec.ID, Syntax: rec.Syntax, Range: rec.Range, Detail: rec.Detail}
	if rec.Path == "" {
		a.doc.Errors = append(a.doc.Errors, ir.DocError{
			Class: "code", ID: rec.ID, Syntax: rec.Syntax, Range: rec.Range, Detail: rec.Detail,
		})
		return
	}
	if fw, ok := a.files[rec.Path]; ok {
		fw.entry.Errors = append(fw.entry.Errors, entry)
		return
	}
	a.doc.Errors = append(a.doc.Errors, ir.DocError{
		Class: "code", ID: rec.ID, File: rec.Path, Syntax: rec.Syntax, Range: rec.Range, Detail: rec.Detail,
	})
}

func (a *assembler) addFileError(file string, rng *ir.Range, id, detail string) {
	fw := a.files[file]
	if fw == nil {
		return
	}
	fw.entry.Errors = append(fw.entry.Errors, ir.ErrorEntry{
		Class: "code", ID: id, Range: rng, Detail: detail,
	})
}

// trackedFor resolves a trackedTypes entry index to its node type (§7.5).
func (a *assembler) trackedFor(list string, index int) (nodeType string, ok bool) {
	if list != "trackedTypes" {
		return "", false
	}
	if len(a.in.TrackedTypes) > 0 {
		if index >= 0 && index < len(a.in.TrackedTypes) {
			return a.in.TrackedTypes[index], true
		}
	}
	return "", false
}

func (a *assembler) finish(in Input) {
	doc := a.doc
	// Files sorted by path (scan order), declarations sorted.
	doc.Files = make([]ir.FileEntry, 0, len(a.files))
	var filePaths []string
	for p := range a.files {
		filePaths = append(filePaths, p)
	}
	sort.Slice(filePaths, func(i, j int) bool { return ir.StringLess(filePaths[i], filePaths[j]) })
	for _, p := range filePaths {
		fw := a.files[p]
		// Sync declaration backbone-ids.
		for i := range fw.entry.Declarations {
			if nid, ok := a.declNodeID[fw.entry.Declarations[i].ID]; ok {
				fw.entry.Declarations[i].BackboneID = nid
			}
		}
		sort.SliceStable(fw.entry.Declarations, func(i, j int) bool {
			if fw.entry.Declarations[i].Range.Start != fw.entry.Declarations[j].Range.Start {
				return rangeStartLess(fw.entry.Declarations[i].Range.Start, fw.entry.Declarations[j].Range.Start)
			}
			return ir.StringLess(fw.entry.Declarations[i].Name, fw.entry.Declarations[j].Name)
		})
		sortFileErrors(fw.entry.Errors)
		sort.SliceStable(fw.entry.Unsupported, func(i, j int) bool {
			ai, aj := fw.entry.Unsupported[i], fw.entry.Unsupported[j]
			as, bs := rangeStartOf(ai.Range), rangeStartOf(aj.Range)
			if as != bs {
				return as < bs
			}
			return ai.Kind < aj.Kind
		})
		if len(fw.entry.Declarations) == 0 {
			fw.entry.Declarations = nil
		}
		if len(fw.entry.Unsupported) == 0 {
			fw.entry.Unsupported = nil
		}
		if len(fw.entry.Errors) == 0 {
			fw.entry.Errors = nil
		}
		doc.Files = append(doc.Files, fw.entry)
	}
	// Nodes sorted by id.
	sort.Slice(a.nodes, func(i, j int) bool { return ir.StringLess(a.nodes[i].node.BackboneID, a.nodes[j].node.BackboneID) })
	for _, nw := range a.nodes {
		doc.Nodes = append(doc.Nodes, *nw.node)
	}
	if doc.Nodes == nil {
		doc.Nodes = []ir.Node{}
	}
	// Edges sorted (from, to, kind).
	edges := make([]ir.Edge, 0, len(a.edges))
	for _, ew := range a.edges {
		edges = append(edges, ew.toIR())
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From != edges[j].From {
			return ir.StringLess(edges[i].From, edges[j].From)
		}
		if edges[i].To != edges[j].To {
			return ir.StringLess(edges[i].To, edges[j].To)
		}
		return ir.StringLess(edges[i].Kind, edges[j].Kind)
	})
	if edges == nil {
		edges = []ir.Edge{}
	}
	doc.Edges = edges
	// Imports sorted (file, range.start, specifier).
	doc.Imports = a.imports
	if doc.Imports == nil {
		doc.Imports = []ir.Import{}
	}
	sort.SliceStable(doc.Imports, func(i, j int) bool {
		if doc.Imports[i].File != doc.Imports[j].File {
			return ir.StringLess(doc.Imports[i].File, doc.Imports[j].File)
		}
		if doc.Imports[i].Range.Start != doc.Imports[j].Range.Start {
			return rangeStartLess(doc.Imports[i].Range.Start, doc.Imports[j].Range.Start)
		}
		return ir.StringLess(doc.Imports[i].Specifier, doc.Imports[j].Specifier)
	})
	// Packages: directories with at least one declaration (§11.9).
	doc.Packages = a.buildPackages()
	// Document errors sorted (§11.13).
	sort.SliceStable(doc.Errors, func(i, j int) bool {
		ai, aj := doc.Errors[i], doc.Errors[j]
		if ai.File != aj.File {
			return ir.StringLess(ai.File, aj.File)
		}
		as, bs := rangeStartOf(ai.Range), rangeStartOf(aj.Range)
		if as != bs {
			return as < bs
		}
		if ai.Class != aj.Class {
			return ai.Class < aj.Class
		}
		return ai.ID < aj.ID
	})
	if len(doc.Errors) == 0 {
		doc.Errors = nil
	}
	_ = filepath.Separator
	_ = strings.TrimSpace
	_ = unicode.IsSpace
	var _ = selector.Compile
}

func (a *assembler) buildPackages() []ir.Package {
	byDir := map[string]*ir.Package{}
	for _, rec := range a.in.Records {
		if rec.Record == "package" {
			byDir[rec.Path] = &ir.Package{Path: rec.Path, ImportPath: rec.ImportPath, Name: rec.Name}
		}
	}
	var out []ir.Package
	for dir, pkg := range byDir {
		hasDecls := false
		for _, sf := range a.scan.Files {
			if dirOf(sf.Path) == dir {
				if fw := a.files[sf.Path]; fw != nil && len(fw.decls) > 0 {
					hasDecls = true
					break
				}
			}
		}
		if hasDecls {
			out = append(out, *pkg)
		}
	}
	sort.Slice(out, func(i, j int) bool { return ir.StringLess(out[i].Path, out[j].Path) })
	return out
}

func dirOf(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[:i]
	}
	return "."
}

func sortFileErrors(errs []ir.ErrorEntry) {
	sort.SliceStable(errs, func(i, j int) bool {
		ai, aj := errs[i], errs[j]
		if (ai.Range == nil) != (aj.Range == nil) {
			return ai.Range == nil
		}
		if ai.Range != nil && aj.Range != nil && ai.Range.Start != aj.Range.Start {
			return rangeStartLess(ai.Range.Start, aj.Range.Start)
		}
		if ai.Class != aj.Class {
			return ai.Class < aj.Class
		}
		return ai.ID < aj.ID
	})
}

func rangeStartOf(r *ir.Range) string {
	if r == nil {
		return ""
	}
	return fmt.Sprintf("%08d:%08d", r.Start[0], r.Start[1])
}

func rangeStartLess(a, b ir.Pos) bool {
	return a[0] < b[0] || (a[0] == b[0] && a[1] < b[1])
}

func (ew *edgeWork) toIR() ir.Edge {
	sources := make([]string, 0, len(ew.sources))
	for s := range ew.sources {
		sources = append(sources, s)
	}
	sort.Strings(sources)
	d := ir.EdgeDerived{Unresolved: ew.unresolved}
	if len(ew.locations) > 0 {
		allIndirect := true
		for _, l := range ew.locations {
			if len(l.Through) == 0 {
				allIndirect = false
				break
			}
		}
		if allIndirect {
			t := true
			d.Indirect = &t
		}
	}
	return ir.Edge{
		From:      ew.from,
		To:        ew.to,
		Kind:      ew.kind,
		Sources:   sources,
		Locations: ew.locations,
		Derived:   d,
	}
}
