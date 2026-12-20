package lspstart

import (
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/hkskip"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/diagnostics"
	"github.com/huseyinonalcom/hoc-backbone/internal/pipeline/emit"
	"github.com/huseyinonalcom/hoc-backbone/internal/pipeline/housekeep"
	"github.com/huseyinonalcom/hoc-backbone/internal/stage/load"
)

// Startup performs S0 housekeeping once and loads the configuration.
// Empty reports the empty configuration, for
// which the server writes the empty artifacts and exits 0.
func Startup(root string, noHousekeeping bool, env []string) (empty bool, terr *diagnostics.ToolError) {
	if !hkskip.Skip(noHousekeeping, env) {
		if terr := housekeep.Housekeep(root, housekeep.Bootstrap); terr != nil {
			return false, terr
		}
	}
	loaded, terr := load.Load(root, nil)
	if terr != nil {
		return false, terr
	}
	if loaded.Empty {
		if terr := emit.Emit(emit.Input{Root: root, Command: "check", Loaded: loaded}); terr != nil {
			return false, terr
		}
		return true, nil
	}
	return false, nil
}
