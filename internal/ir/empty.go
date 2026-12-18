package ir

import "github.com/huseyinonalcom/hoc-backbone/internal/version"

// EmptyIR is the IR written for an empty configuration (§2.3, §11.3):
// empty arrays and zero repo counts.
func EmptyIR(configHash, runID string) IR {
	return IR{
		IRVersion:  IRVersion,
		ConfigHash: configHash,
		Files:      []FileEntry{},
		Nodes:      []Node{},
		Edges:      []Edge{},
		Imports:    []Import{},
		Derived:    RepoDerived{},
		Meta: Meta{
			Kernel:   Kernel{Name: version.Name, Version: version.Version},
			Adapters: []AdapterInfo{},
			RunID:    runID,
			Stage:    "final",
		},
	}
}

// EmptyEvaluation is the evaluation output of an empty configuration (§2.3, §17).
func EmptyEvaluation(configHash, runID string) Evaluation {
	return Evaluation{
		IRVersion:    IRVersion,
		ConfigHash:   configHash,
		Results:      []Result{},
		Suppressed:   []Result{},
		IgnoreStatus: []IgnoreStatus{},
		Summary:      Summary{},
		Meta: EvalMeta{
			Kernel:   Kernel{Name: version.Name, Version: version.Version},
			Adapters: []AdapterInfo{},
			RunID:    runID,
		},
	}
}

// ToolEvaluation is the evaluation output written on a tool error (§15.2).
// configHash is set only when lowering succeeded.
func ToolEvaluation(runID string, body ToolErrorBody, configHash string) Evaluation {
	ev := Evaluation{
		IRVersion:    IRVersion,
		ConfigHash:   configHash,
		Results:      []Result{},
		Suppressed:   []Result{},
		IgnoreStatus: []IgnoreStatus{},
		Summary:      Summary{},
		ToolError:    &body,
		Meta: EvalMeta{
			Kernel:   Kernel{Name: version.Name, Version: version.Version},
			Adapters: []AdapterInfo{},
			RunID:    runID,
		},
	}
	return ev
}

// EmptyGraph is graph.json with no vertices (§18.4).
func EmptyGraph(runID string) Graph {
	return Graph{
		IRVersion: IRVersion,
		Vertices:  []Vertex{},
		Edges:     []GraphEdge{},
		Meta: GraphMeta{
			Kernel: Kernel{Name: version.Name, Version: version.Version},
			RunID:  runID,
		},
	}
}
