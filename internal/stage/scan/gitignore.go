package scan

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/gitignored"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/gitrulematch"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/gitrules"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/gitrule"
)

// Per-directory .gitignore files, last match wins (deeper files override
// shallower, and later lines override earlier ones in a file).
// `.git/info/exclude` and the global excludes file are not read
// (documented subset).

// ignoreStack is the set of .gitignore rules in force at a walk position.
type ignoreStack struct {
	rules []gitrule.Rule
	marks []int // one mark per directory depth ("." = 0, "src" = 1, ...)
}

func depthOf(relSlash string) int {
	if relSlash == "." || relSlash == "" {
		return 0
	}
	return strings.Count(relSlash, "/") + 1
}

// enter loads dir's .gitignore for its subtree, unwinding deeper marks
// first. WalkDir visits directories depth-first pre-order, so marks align.
func (s *ignoreStack) enter(absDir, relSlash string) {
	depth := depthOf(relSlash)
	for len(s.marks) > depth {
		s.pop(s.marks[len(s.marks)-1])
		s.marks = s.marks[:len(s.marks)-1]
	}
	if len(s.marks) == depth {
		s.marks = append(s.marks, s.push(relSlash, absDir))
	}
}

func (s *ignoreStack) push(dirRel, absDir string) int {
	return s.pushFiltered(dirRel, absDir, "")
}

// pushFiltered loads one .gitignore, dropping every pattern the
// opt-in disregards below walkRootRel (non-empty only): a
// pattern from a file at or above the walk root is disregarded
// below it when it matches the walk root or an ancestor of it, or
// ends in "/**" and its part before "/**" does.
func (s *ignoreStack) pushFiltered(dirRel, absDir, walkRootRel string) int {
	mark := len(s.rules)
	data, err := os.ReadFile(filepath.Join(absDir, ".gitignore"))
	if err != nil {
		return mark
	}
	for _, r := range gitrules.Parse(dirRel, string(data)) {
		if walkRootRel != "" && disregardedBelow(r, walkRootRel) {
			continue
		}
		s.rules = append(s.rules, r)
	}
	return mark
}

func disregardedBelow(r gitrule.Rule, walkRootRel string) bool {
	var cands []string
	for p := walkRootRel; p != "" && p != "."; {
		cands = append(cands, p)
		i := strings.LastIndex(p, "/")
		if i < 0 {
			break
		}
		p = p[:i]
	}
	for _, c := range cands {
		if gitrulematch.Match(r, c, true) {
			return true
		}
	}
	if strings.HasSuffix(r.Pattern, "/**") {
		t := r
		t.Pattern = strings.TrimSuffix(r.Pattern, "/**")
		for _, c := range cands {
			if gitrulematch.Match(t, c, true) {
				return true
			}
		}
	}
	return false
}

func (s *ignoreStack) pop(mark int) { s.rules = s.rules[:mark] }

// ignored reports whether relPath (repo-relative slash path) is ignored.
// isDir affects dir-only patterns.
func (s *ignoreStack) ignored(relPath string, isDir bool) bool {
	return gitignored.Ignored(s.rules, relPath, isDir)
}
