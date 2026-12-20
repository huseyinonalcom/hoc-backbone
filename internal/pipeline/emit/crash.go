package emit

import (
	"path/filepath"
	"sort"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/atomicwrite"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/canon"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/order"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/diagnostics"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
)

// writeCrashReport writes .backbone/artifacts/crash/<runId>.json
// when the run contained kernel faults, faults sorted
// by (file, range.start, id) with absent values first. crashes adds
// one file-less fault per crashed adapter with its error and
// stderr; the per-file crash faults carry only the error.
func writeCrashReport(root string, doc *ir.IR, crashes map[string]ir.FaultDetail) *diagnostics.ToolError {
	adapterFor := map[string]ir.FaultAdapter{}
	for _, ai := range doc.Meta.Adapters {
		adapterFor[ai.Language] = ir.FaultAdapter{Language: ai.Language, AdapterVersion: ai.AdapterVersion}
	}
	detail := func(id, msg, lang string) ir.FaultDetail {
		if msg == "" {
			msg = id
		}
		d := ir.FaultDetail{Message: msg}
		if id == "backbone/adapter/crash" {
			if a, ok := adapterFor[lang]; ok {
				aa := a
				d.Adapter = &aa
			}
		}
		return d
	}
	var faults []ir.Fault
	for _, f := range doc.Files {
		for _, er := range f.Errors {
			if er.Class != "kernel" {
				continue
			}
			msg := er.Detail
			if c, ok := crashes[f.Language]; ok && er.ID == "backbone/adapter/crash" && msg == "" {
				msg = c.Message
			}
			faults = append(faults, ir.Fault{ID: er.ID, File: f.Path, Range: er.Range, Detail: detail(er.ID, msg, f.Language)})
		}
	}
	langs := make([]string, 0, len(crashes))
	for lang := range crashes {
		langs = append(langs, lang)
	}
	sort.Strings(langs)
	for _, lang := range langs {
		d := detail("backbone/adapter/crash", crashes[lang].Message, lang)
		d.Stderr = crashes[lang].Stderr
		if d.Adapter == nil {
			d.Adapter = &ir.FaultAdapter{Language: lang}
		}
		faults = append(faults, ir.Fault{ID: "backbone/adapter/crash", Detail: d})
	}
	for _, er := range doc.Errors {
		if er.Class != "kernel" {
			continue
		}
		faults = append(faults, ir.Fault{ID: er.ID, File: er.File, Range: er.Range, Detail: detail(er.ID, er.Detail, "")})
	}
	if len(faults) == 0 {
		return nil
	}
	sort.SliceStable(faults, func(i, j int) bool {
		a, b := faults[i], faults[j]
		if a.File != b.File {
			return order.Less(a.File, b.File)
		}
		aNil, bNil := a.Range == nil, b.Range == nil
		if aNil != bNil {
			return aNil
		}
		if !aNil {
			as, bs := a.Range.Start, b.Range.Start
			if as != bs {
				return as[0] < bs[0] || (as[0] == bs[0] && as[1] < bs[1])
			}
		}
		return a.ID < b.ID
	})
	report := ir.CrashReport{
		Faults: faults,
		Meta:   ir.CrashMeta{Kernel: doc.Meta.Kernel, RunID: doc.Meta.RunID, Adapters: doc.Meta.Adapters},
	}
	b, err := canon.Marshal(report)
	if err != nil {
		return ioErr(err)
	}
	rel := ".backbone/artifacts/crash/" + doc.Meta.RunID + ".json"
	if err := atomicwrite.Write(filepath.Join(root, filepath.FromSlash(rel)), b); err != nil {
		return ioErr(err)
	}
	return nil
}
