package emit

import (
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/version"
)

// emptyIR is the IR written for an empty configuration:
// empty arrays and zero repo counts.
func emptyIR(configHash, runID string) ir.IR {
	return ir.IR{
		IRVersion:  ir.IRVersion,
		ConfigHash: configHash,
		Files:      []ir.FileEntry{},
		Nodes:      []ir.Node{},
		Edges:      []ir.Edge{},
		Imports:    []ir.Import{},
		Derived:    ir.RepoDerived{},
		Meta: ir.Meta{
			Kernel:   ir.Kernel{Name: version.Name, Version: version.Version},
			Adapters: []ir.AdapterInfo{},
			RunID:    runID,
			Stage:    "final",
		},
	}
}

// emptyEvaluation is the evaluation output of an empty configuration.
func emptyEvaluation(configHash, runID string) ir.Evaluation {
	return ir.Evaluation{
		IRVersion:    ir.IRVersion,
		ConfigHash:   configHash,
		Results:      []ir.Result{},
		Suppressed:   []ir.Result{},
		IgnoreStatus: []ir.IgnoreStatus{},
		Summary:      ir.Summary{},
		Meta: ir.EvalMeta{
			Kernel:   ir.Kernel{Name: version.Name, Version: version.Version},
			Adapters: []ir.AdapterInfo{},
			RunID:    runID,
		},
	}
}

// toolEvaluation is the evaluation output written on a tool error.
// configHash is set only when lowering succeeded.
func toolEvaluation(runID string, body ir.ToolErrorBody, configHash string) ir.Evaluation {
	ev := ir.Evaluation{
		IRVersion:    ir.IRVersion,
		ConfigHash:   configHash,
		Results:      []ir.Result{},
		Suppressed:   []ir.Result{},
		IgnoreStatus: []ir.IgnoreStatus{},
		Summary:      ir.Summary{},
		ToolError:    &body,
		Meta: ir.EvalMeta{
			Kernel:   ir.Kernel{Name: version.Name, Version: version.Version},
			Adapters: []ir.AdapterInfo{},
			RunID:    runID,
		},
	}
	return ev
}

// emptyGraph is graph.json with no vertices.
func emptyGraph(runID string) ir.Graph {
	return ir.Graph{
		IRVersion: ir.IRVersion,
		Vertices:  []ir.Vertex{},
		Edges:     []ir.GraphEdge{},
		Meta: ir.GraphMeta{
			Kernel: ir.Kernel{Name: version.Name, Version: version.Version},
			RunID:  runID,
		},
	}
}
