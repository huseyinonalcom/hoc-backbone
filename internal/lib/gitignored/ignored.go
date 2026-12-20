// Package gitignored applies a set of .gitignore rules to a path.
package gitignored

import (
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/gitrulematch"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/gitrule"
)

// Ignored reports whether relPath (a repo-relative slash path) is
// ignored by rules, ordered shallow to deep and in file order: the last
// matching rule wins. isDir affects directory-only rules.
func Ignored(rules []gitrule.Rule, relPath string, isDir bool) bool {
	result := false
	for _, r := range rules {
		if gitrulematch.Match(r, relPath, isDir) {
			result = !r.Negate
		}
	}
	return result
}
