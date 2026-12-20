package runout

import (
	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/scanset"
)

// Output is one scan→suppression evaluation without artifact
// emission or console output (shared by check and the LSP).
// Kept and Suppressed are unsorted and unfiltered (no partial filters).
type Output struct {
	Doc          *ir.IR
	ScanRes      *scanset.Result
	Cfg          *config.Config
	Loaded       config.LoadResult
	LoweredBytes []byte
	ConfigHash   string
	RunID        string
	Meta         ir.Meta
	Kept         []ir.Result
	Suppressed   []ir.Result
	Status       []ir.IgnoreStatus
	DiagResults  []ir.Result
	// Graph artifacts rendered at S5, written at S8.
	Graph     ir.Graph
	GraphJSON []byte
	GraphMMD  []byte
	GraphDOT  []byte
	// Crashes is the error and stderr of each crashed adapter, by
	// language.
	Crashes map[string]ir.FaultDetail
}

// Cancelled reports a pipeline run cancelled before it reached the
// emit state (LSP superseding runs). No artifacts are written.
type Cancelled struct{}

func (Cancelled) Error() string { return "backbone: run cancelled" }
