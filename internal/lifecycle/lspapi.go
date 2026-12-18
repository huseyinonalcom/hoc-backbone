package lifecycle

import (
	"io"
	"sort"
	"time"

	"github.com/huseyinonalcom/hoc-backbone/internal/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/diagnostics"
	"github.com/huseyinonalcom/hoc-backbone/internal/housekeeping"
	"github.com/huseyinonalcom/hoc-backbone/internal/ir"
	"github.com/huseyinonalcom/hoc-backbone/internal/rules"
)

// FullOutput is one completed LSP pipeline run (§22.3): the final IR,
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
	// modules this run loaded (§22.3 watched-files trigger).
	ConfigPaths []string
}

// LSPStartup performs S0 housekeeping once and loads the configuration
// (§22.3 startup). Empty reports the §2.3 empty configuration, for
// which the server writes the empty artifacts and exits 0.
func LSPStartup(root string, noHousekeeping bool, env []string) (empty bool, terr *diagnostics.ToolError) {
	if !housekeeping.Skip(noHousekeeping, env) {
		if terr := s0(root); terr != nil {
			return false, terr
		}
	}
	loaded, terr := config.Load(root)
	if terr != nil {
		return false, terr
	}
	if loaded.Empty {
		if terr := emitEmpty(root, "check", loaded, io.Discard); terr != nil {
			return false, terr
		}
		return true, nil
	}
	return false, nil
}

// FullRunLSP runs one full pipeline over the on-disk configuration
// (freshly loaded, §22.3), optionally with buffer overlays for a
// file-local run. When emit is true the run writes artifacts like
// check under the §3.8 lock; file-local runs pass emit=false and write
// nothing. A cancelled run returns ErrCancelled before any emit.
func FullRunLSP(root string, overlays map[string][]byte, emit bool, cancelled func() bool) (*FullOutput, error) {
	// §22.3/§3.8: emitting runs take the lock before loading, like
	// Run, so the evaluated configuration and the config-line removal
	// happen under the same lock acquisition.
	var lock *housekeeping.Lock
	if emit {
		var err error
		lock, err = housekeeping.Acquire(root, io.Discard)
		if err != nil {
			return nil, &diagnostics.ToolError{ID: "backbone/tool/io", Message: "cannot lock .backbone/lock: " + err.Error()}
		}
		defer lock.Release()
	}
	// Buffer overlays also stand in for config modules (§22.3
	// file-local runs over backbone.config.mts itself), so an
	// unsaved invalid edit reports instead of evaluating disk.
	loaded, terr := config.LoadOverlays(root, overlays)
	if terr != nil {
		return nil, terr
	}
	if loaded.Empty {
		return &FullOutput{Empty: true}, nil
	}
	if emit {
		if merr := dropConfigLine(root); merr != nil {
			return nil, merr
		}
	}
	// Buffer runs are partial (§14.4): no stale facts, no
	// on:"ignoreEntry" rule evaluation.
	out, perr := runPipeline(root, loaded, nil, overlays, cancelled, false, len(overlays) > 0)
	if perr != nil {
		return nil, perr
	}
	kept := append([]ir.Result{}, out.Kept...)
	suppressed := append([]ir.Result{}, out.Suppressed...)
	status := append([]ir.IgnoreStatus{}, out.Status...)
	rules.SortResults(kept)
	rules.SortResults(suppressed)
	sort.Slice(status, func(i, j int) bool { return status[i].ID < status[j].ID })
	evaluation := buildEvaluation(out, kept, suppressed, status)
	if emit {
		if cancelled != nil && cancelled() {
			return nil, ErrCancelled
		}
		if terr := emitNonEmpty(root, "check", loaded, out, evaluation, io.Discard); terr != nil {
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
	}, nil
}
