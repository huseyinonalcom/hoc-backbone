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
	path := filepath.Join(root, FileName)
	b, err := os.ReadFile(path)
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
	if IsTemplate(b) {
		return LoadResult{Empty: true, Exists: true, Bytes: b}, nil
	}
	low, err := Lower(root)
	if err != nil {
		return LoadResult{Exists: true, Bytes: b}, asToolError(err)
	}
	return LoadResult{Empty: low.EmptyResult(), Exists: true, Bytes: b, Lowered: low}, nil
}

// asToolError converts evaluation/lowering errors to §15.2 tool errors.
func asToolError(err error) *diagnostics.ToolError {
	var ee *evalError
	if errors.As(err, &ee) {
		return &diagnostics.ToolError{ID: ee.id, Message: ee.msg, File: ee.file, Line: ee.line, Col: ee.col}
	}
	var te *diagnostics.ToolError
	if errors.As(err, &te) {
		return te
	}
	return &diagnostics.ToolError{ID: "backbone/config/invalid", Message: err.Error()}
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
