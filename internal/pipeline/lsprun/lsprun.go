package lsprun

import (
	"io"
	"sort"
	"time"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/evalbuild"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/lock"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/resultsort"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/scanlangs"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/diagnostics"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/runout"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/watchset"
	"github.com/huseyinonalcom/hoc-backbone/internal/pipeline/emit"
	"github.com/huseyinonalcom/hoc-backbone/internal/pipeline/execute"
	"github.com/huseyinonalcom/hoc-backbone/internal/pipeline/housekeep"
	"github.com/huseyinonalcom/hoc-backbone/internal/stage/load"
	"github.com/huseyinonalcom/hoc-backbone/internal/stage/watch"
)

// FullOutput is one completed LSP pipeline run: the final IR,
// the lowered configuration, and the sorted evaluation without
// partial filters.
type FullOutput struct {
	Empty      bool
	Doc        *ir.IR
	Config     *config.Config
	Evaluation ir.Evaluation
	Kept       []ir.Result
	Suppressed []ir.Result
	RunID      string
	FinishedAt time.Time
	// ConfigPaths are the absolute filesystem paths of the config
	// modules this run loaded.
	ConfigPaths []string
	// Watch is what the configuration's generators read.
	Watch *watchset.Set
	// Languages are the sorted languages of the scanned files.
	Languages []string
}

// Request is one LSP pipeline run.
type Request struct {
	Root string
	// Overlays maps absolute paths to unsaved buffer contents for a
	// file-local run.
	Overlays map[string][]byte
	// Emit writes artifacts like check and missing or stale generator
	// outputs, under the lock; file-local runs write nothing.
	Emit      bool
	Cancelled func() bool
	// Observe receives harvest timings (benchmarks).
	Observe func(kind string, n int, d time.Duration)
}

// FullRun runs one full pipeline over the on-disk configuration
// (freshly loaded), optionally with buffer overlays. A cancelled run
// returns runout.Cancelled before any emit.
func FullRun(req Request) (*FullOutput, error) {
	root, overlays, emitting, cancelled := req.Root, req.Overlays, req.Emit, req.Cancelled
	// Emitting runs take the lock before loading, like
	// Run, so the evaluated configuration and the config-line removal
	// happen under the same lock acquisition.
	if emitting {
		release, err := lock.Acquire(root, io.Discard)
		if err != nil {
			return nil, &diagnostics.ToolError{ID: "backbone/tool/io", Message: "cannot lock .backbone/lock: " + err.Error()}
		}
		defer release()
	}
	// Buffer overlays also stand in for config modules
	// file-local runs over backbone.config.mts itself), so an
	// unsaved invalid edit reports instead of evaluating disk.
	loaded, terr := load.Load(root, overlays)
	if terr != nil {
		return nil, terr
	}
	if loaded.Empty {
		return &FullOutput{Empty: true}, nil
	}
	if emitting {
		if merr := housekeep.Housekeep(root, housekeep.DropConfigLine); merr != nil {
			return nil, merr
		}
	}
	// Buffer runs are partial: no stale facts, no
	// on:"ignoreEntry" rule evaluation.
	out, perr := execute.Execute(execute.Input{
		Root: root, Loaded: loaded, Overlays: overlays, Cancelled: cancelled,
		Partial: len(overlays) > 0, WriteOutputs: emitting, Observe: req.Observe,
	})
	if perr != nil {
		return nil, perr
	}
	kept := append([]ir.Result{}, out.Kept...)
	suppressed := append([]ir.Result{}, out.Suppressed...)
	status := append([]ir.IgnoreStatus{}, out.Status...)
	resultsort.Sort(kept)
	resultsort.Sort(suppressed)
	sort.Slice(status, func(i, j int) bool { return status[i].ID < status[j].ID })
	evaluation := evalbuild.Build(out, kept, suppressed, status)
	if emitting {
		if cancelled != nil && cancelled() {
			return nil, runout.Cancelled{}
		}
		if terr := emit.Emit(emit.Input{Root: root, Command: "check", Loaded: loaded, Output: out, Evaluation: evaluation}); terr != nil {
			return nil, terr
		}
	}
	var configPaths []string
	if loaded.Lowered != nil {
		for _, m := range loaded.Lowered.Modules {
			if m.Path != "" {
				configPaths = append(configPaths, m.Path)
			}
		}
	}
	return &FullOutput{
		Doc:         out.Doc,
		Config:      out.Cfg,
		Evaluation:  evaluation,
		Kept:        kept,
		Suppressed:  suppressed,
		RunID:       out.RunID,
		FinishedAt:  time.Now(),
		ConfigPaths: configPaths,
		Watch:       watch.Watch(out.Cfg),
		Languages:   scanlangs.Languages(out.ScanRes),
	}, nil
}
