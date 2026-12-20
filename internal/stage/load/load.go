package load

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/diagnostics"
)

// Load reads and lowers the config file. A missing file and exact
// templates are empty without parsing; anything else goes through
// static evaluation and lowering. With editor buffer overlays, when
// the root config (or an imported module) is present in overlays,
// keyed by absolute path, its buffer bytes stand in for disk —
// for the template check, the returned bytes, and evaluation.
func Load(root string, overlays map[string][]byte) (config.LoadResult, *diagnostics.ToolError) {
	path := filepath.Join(root, config.FileName)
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
				return config.LoadResult{Empty: true}, nil
			}
			return config.LoadResult{}, &diagnostics.ToolError{
				ID:      "backbone/tool/io",
				Message: "cannot read " + config.FileName + ": " + err.Error(),
				File:    config.FileName,
			}
		}
	}
	if isTemplate(b) {
		return config.LoadResult{Empty: true, Exists: true, Bytes: b}, nil
	}
	low, err := lowerOverlays(root, overlays)
	if err != nil {
		return config.LoadResult{Exists: true, Bytes: b}, asToolError(err)
	}
	return config.LoadResult{Empty: emptyResult(low), Exists: true, Bytes: b, Lowered: low}, nil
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
		all := append([]*diagnostics.ToolError{te}, te.More...)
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

// asToolError converts evaluation/lowering errors to tool errors.
func asToolError(err error) *diagnostics.ToolError {
	all := toolErrorsOf(err)
	if len(all) == 0 {
		return &diagnostics.ToolError{ID: "backbone/config/invalid", Message: err.Error()}
	}
	all[0].More = all[1:]
	return all[0]
}

// isTemplate reports whether b is exactly a template (LF
// terminated), so emptiness is decided without parsing.
func isTemplate(b []byte) bool {
	s := string(b)
	return s == config.UntypedTemplate || s == config.TypedTemplate
}
