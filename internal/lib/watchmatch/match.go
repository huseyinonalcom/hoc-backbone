package watchmatch

import (
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/model/watchset"
)

// Match reports whether the repo-relative path rel is a template or
// matches an output path of some generator.
func Match(w *watchset.Set, rel string) bool {
	if w == nil || rel == "" {
		return false
	}
	if rel == ".backbone" || strings.HasPrefix(rel, ".backbone/") {
		return false
	}
	if w.Exact[rel] {
		return true
	}
	for _, re := range w.Patterns {
		if re.MatchString(rel) {
			return true
		}
	}
	return false
}
