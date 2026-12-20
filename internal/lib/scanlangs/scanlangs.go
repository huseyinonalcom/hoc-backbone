// Package scanlangs lists the languages of a scan.
package scanlangs

import (
	"sort"

	"github.com/huseyinonalcom/hoc-backbone/internal/model/scanset"
)

// Languages returns the sorted languages of the scanned files.
func Languages(res *scanset.Result) []string {
	seen := map[string]bool{}
	langs := []string{}
	if res == nil {
		return langs
	}
	for _, f := range res.Files {
		for _, l := range f.Languages {
			if !seen[l] {
				seen[l] = true
				langs = append(langs, l)
			}
		}
	}
	sort.Strings(langs)
	return langs
}
