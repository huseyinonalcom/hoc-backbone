// Package languages answers which languages a repository's
// configuration scans, without harvesting.
package languages

import (
	"errors"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/scanlangs"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/diagnostics"
	"github.com/huseyinonalcom/hoc-backbone/internal/stage/load"
	"github.com/huseyinonalcom/hoc-backbone/internal/stage/scan"
)

// Languages loads the configuration under root and returns the sorted
// languages of its scan set; an empty configuration scans none. It
// writes nothing.
func Languages(root string) ([]string, *diagnostics.ToolError) {
	loaded, terr := load.Load(root, nil)
	if terr != nil {
		return nil, terr
	}
	if loaded.Empty {
		return []string{}, nil
	}
	var modulePaths []string
	for _, m := range loaded.Lowered.Modules {
		modulePaths = append(modulePaths, m.Source)
	}
	res, err := scan.Compute(root, loaded.Lowered.Config, modulePaths, nil)
	if err != nil {
		var te *diagnostics.ToolError
		if errors.As(err, &te) {
			return nil, te
		}
		return nil, &diagnostics.ToolError{ID: "backbone/tool/io", Message: err.Error()}
	}
	return scanlangs.Languages(res), nil
}
