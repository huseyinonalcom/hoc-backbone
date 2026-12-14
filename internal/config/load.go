package config

import (
	"os"
	"path/filepath"

	"github.com/hoc/backbone/internal/diagnostics"
	"github.com/hoc/backbone/internal/stub"
)

// FileName is the only supported config file name (§4.1).
const FileName = "backbone.config.mts"

// LoadResult is the outcome of S1 for this starter.
type LoadResult struct {
	// Empty is true when the configuration is empty (§2.3, §4.5).
	Empty bool
	// Exists is true when backbone.config.mts is on disk.
	Exists bool
	// Bytes are the file contents when Exists.
	Bytes []byte
}

// Load classifies the config file. A missing file and the exact §3.4
// templates are empty without parsing. Any other file needs the static
// evaluator (§4.2), which is not implemented, so the run stops with
// backbone/config/parser-missing (§6.4).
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
	return LoadResult{Exists: true, Bytes: b}, &diagnostics.ToolError{
		ID:      "backbone/config/parser-missing",
		Message: "config is not an empty §3.4 template; static evaluation (§4.2) is not implemented in this starter",
		File:    FileName,
	}
}

// Lower is the §4.5 lowering pipeline.
//
// TODO(§4.2): evaluate the module statically from the TS adapter parse tree.
// TODO(§4.3): resolve relative, package, and backbone/presets/<name> specifiers.
// TODO(§5): expand presets depth-first, qualify ids, merge, apply overrides.
// TODO(§4.5): validate Appendix A.1 and drop empty top-level keys.
func Lower(root string) (*Config, error) {
	return nil, stub.TODO("§4.5", "config lowering")
}

// ResolveBackbonePackage reports whether the typed §3.4 template should be
// written. This starter treats a resolvable package as node_modules/backbone
// existing at the repo root. Full Node exports resolution is part of §4.3.
func ResolveBackbonePackage(root string) bool {
	info, err := os.Stat(filepath.Join(root, "node_modules", "backbone"))
	return err == nil && info.IsDir()
}
