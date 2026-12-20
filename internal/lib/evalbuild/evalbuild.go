package evalbuild

import (
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/runout"
)

// Build assembles the evaluation from a pipeline output
// with already-filtered result lists.
func Build(out *runout.Output, kept, suppressed []ir.Result, status []ir.IgnoreStatus) ir.Evaluation {
	if kept == nil {
		kept = []ir.Result{}
	}
	if suppressed == nil {
		suppressed = []ir.Result{}
	}
	if status == nil {
		status = []ir.IgnoreStatus{}
	}
	summary := ir.Summary{Suppressed: len(suppressed)}
	for _, r := range kept {
		switch r.Severity {
		case "error":
			summary.Error++
		case "warning":
			summary.Warning++
		case "info":
			summary.Info++
		}
	}
	return ir.Evaluation{
		IRVersion:    ir.IRVersion,
		ConfigHash:   out.ConfigHash,
		Results:      kept,
		Suppressed:   suppressed,
		IgnoreStatus: status,
		Summary:      summary,
		Meta: ir.EvalMeta{
			Kernel:   out.Meta.Kernel,
			Adapters: out.Meta.Adapters,
			RunID:    out.RunID,
		},
	}
}
