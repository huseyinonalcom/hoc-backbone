package config

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/huseyinonalcom/hoc-backbone/internal/diagnostics"
)

// FileName is the only supported config file name (§4.1).
const FileName = "backbone.config.mts"

// LoadResult is the outcome of S1 (§4, §5).
type LoadResult struct {
	// Empty is true when the configuration is empty (§2.3, §4.5).
	Empty bool
	// Exists is true when backbone.config.mts is on disk.
	Exists bool
	// Bytes are the file contents when Exists.
	Bytes []byte
	// Lowered is the lowered configuration. Nil only on the template
	// fast path (Bytes then hold an exact §3.4 template).
	Lowered *Lowered
}

// Load reads and lowers the config file. A missing file and exact §3.4
// templates are empty without parsing (§2.3); anything else goes through
// static evaluation and lowering (§4.2-§5).
func Load(root string) (LoadResult, *diagnostics.ToolError) {
	return LoadOverlays(root, nil)
}

// LoadOverlays is Load with editor buffer overlays (§22.3): when
// the root config (or an imported module) is present in overlays,
// keyed by absolute path, its buffer bytes stand in for disk —
// for the template check, the returned bytes, and evaluation.
func LoadOverlays(root string, overlays map[string][]byte) (LoadResult, *diagnostics.ToolError) {
	path := filepath.Join(root, FileName)
	normalized := normalizeOverlays(overlays)
	b, hasOverlay := normalized[filepath.Clean(path)]
	if hasOverlay {
		if real, err := filepath.EvalSymlinks(filepath.Clean(path)); err == nil {
			if ob, ok := normalized[real]; ok {
				b = ob
			}
		}
	} else {
		var err error
		b, err = os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				return LoadResult{Empty: true}, nil
			}
			return LoadResult{}, &diagnostics.ToolError{
				ID:      "backbone/tool/io",
				Message: "cannot read " + FileName + ": " + err.Error(),
				File:    FileName,
			}
		}
	}
	if IsTemplate(b) {
		return LoadResult{Empty: true, Exists: true, Bytes: b}, nil
	}
	low, err := LowerOverlays(root, overlays)
	if err != nil {
		return LoadResult{Exists: true, Bytes: b}, asToolError(err)
	}
	return LoadResult{Empty: low.EmptyResult(), Exists: true, Bytes: b, Lowered: low}, nil
}

// toolErrorsOf flattens evaluation/lowering errors to tool
// errors in report order: collected missing references first (in
// source order), then any ToolError with its More siblings.
func toolErrorsOf(err error) []*diagnostics.ToolError {
	if err == nil {
		return nil
	}
	var me *multiEvalError
	if errors.As(err, &me) {
		out := make([]*diagnostics.ToolError, 0, len(me.errs))
		for _, ee := range me.errs {
			out = append(out, &diagnostics.ToolError{ID: ee.id, Message: ee.msg, File: ee.file, Line: ee.line, Col: ee.col})
		}
		return out
	}
	var te *diagnostics.ToolError
	if errors.As(err, &te) {
		all := te.All()
		for _, one := range all {
			one.More = nil
		}
		return all
	}
	var ee *evalError
	if errors.As(err, &ee) {
		return []*diagnostics.ToolError{{ID: ee.id, Message: ee.msg, File: ee.file, Line: ee.line, Col: ee.col}}
	}
	return []*diagnostics.ToolError{{ID: "backbone/config/invalid", Message: err.Error()}}
}

// combineToolErrs folds a flat error list into the first error
// with the rest in More (nil for an empty list). Siblings are
// detached first: an error that already carries More (a combined
// sub-report) must not re-report its siblings when Format recurses.
func combineToolErrs(errs []*diagnostics.ToolError) error {
	if len(errs) == 0 {
		return nil
	}
	for _, te := range errs {
		te.More = nil
	}
	errs[0].More = errs[1:]
	return errs[0]
}

// asToolError converts evaluation/lowering errors to §15.2 tool errors.
func asToolError(err error) *diagnostics.ToolError {
	all := toolErrorsOf(err)
	if len(all) == 0 {
		return &diagnostics.ToolError{ID: "backbone/config/invalid", Message: err.Error()}
	}
	all[0].More = all[1:]
	return all[0]
}

// ResolveBackbonePackage reports whether the typed §3.4 template should be
// written: package "backbone" resolves from the repo root (§3.4, full
// §4.3 package resolution: node_modules ancestors, exports/main entry).
func ResolveBackbonePackage(root string) bool {
	abs, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	_, ok := findPackage("backbone", abs)
	return ok
}
