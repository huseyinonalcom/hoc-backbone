package records

import (
	"sort"

	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/harvest"
	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/protocol"
)

// Of returns the full ordered NDJSON record sequence for the
// result: packages sorted by path, units sorted by first
// member, files in emit order (Files is sorted by path and emit is a
// sorted subset), diagnostics sorted with file-less first, then one
// end record. File records carry their imports.
func Of(r *harvest.Result) []protocol.HarvestRecord {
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
	diags := append([]harvest.Diagnostic(nil), r.Diags...)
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

func diagLess(a, b harvest.Diagnostic) bool {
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

func diagRangeStart(d harvest.Diagnostic) protocol.Pos {
	if d.Range == nil {
		return protocol.Pos{0, 0}
	}
	return d.Range.Start
}

func rangeStartLess(a, b protocol.Pos) bool {
	return a[0] < b[0] || (a[0] == b[0] && a[1] < b[1])
}
