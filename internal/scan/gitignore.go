package scan

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// Minimal gitignore(5) matching for the walk (§6.3): per-directory
// .gitignore files, last match wins (deeper files override shallower, and
// later lines override earlier ones in a file), `!` negation, leading `/`
// anchoring, trailing `/` directory-only, `**` segments. `.git/info/
// exclude` and the global excludes file are not read (documented subset).

type ignoreRule struct {
	baseDir  string // repo-relative slash dir the .gitignore sits in ("" = root)
	pattern  string
	negate   bool
	dirOnly  bool
	anchored bool
}

// ignoreStack is the set of .gitignore rules in force at a walk position.
type ignoreStack struct {
	rules []ignoreRule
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
// §6.2 opt-in disregards below walkRootRel (non-empty only): a
// pattern from a file at or above the walk root is disregarded
// below it when it matches the walk root or an ancestor of it, or
// ends in "/**" and its part before "/**" does.
func (s *ignoreStack) pushFiltered(dirRel, absDir, walkRootRel string) int {
	mark := len(s.rules)
	data, err := os.ReadFile(filepath.Join(absDir, ".gitignore"))
	if err != nil {
		return mark
	}
	for _, line := range strings.Split(string(data), "\n") {
		if r, ok := parseIgnoreLine(dirRel, strings.TrimSuffix(line, "\r")); ok {
			if walkRootRel != "" && disregardedBelow(r, walkRootRel) {
				continue
			}
			s.rules = append(s.rules, r)
		}
	}
	return mark
}

func disregardedBelow(r ignoreRule, walkRootRel string) bool {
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
		if r.matches(c, true) {
			return true
		}
	}
	if strings.HasSuffix(r.pattern, "/**") {
		t := r
		t.pattern = strings.TrimSuffix(r.pattern, "/**")
		for _, c := range cands {
			if t.matches(c, true) {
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
	result := false
	for _, r := range s.rules {
		if r.matches(relPath, isDir) {
			result = !r.negate
		}
	}
	return result
}

func parseIgnoreLine(baseDir, line string) (ignoreRule, bool) {
	if line == "" || strings.HasPrefix(line, "#") {
		return ignoreRule{}, false
	}
	// Trailing spaces are stripped unless escaped with backslash.
	for strings.HasSuffix(line, " ") && !strings.HasSuffix(line, "\\ ") {
		line = strings.TrimSuffix(line, " ")
	}
	line = strings.ReplaceAll(line, `\ `, " ")
	line = strings.ReplaceAll(line, `\#`, "#")
	r := ignoreRule{baseDir: baseDir}
	if strings.HasPrefix(line, "!") {
		r.negate = true
		line = line[1:]
	} else if strings.HasPrefix(line, `\!`) {
		line = line[1:]
	}
	if strings.HasSuffix(line, "/") {
		r.dirOnly = true
		line = strings.TrimSuffix(line, "/")
	}
	if strings.HasPrefix(line, "/") {
		r.anchored = true
		line = line[1:]
	} else if strings.Contains(line[:max(0, len(line)-1)], "/") {
		// A slash anywhere but the end anchors the pattern.
		r.anchored = true
	}
	if line == "" {
		return ignoreRule{}, false
	}
	r.pattern = norm.NFC.String(line)
	return r, true
}

func (r ignoreRule) matches(relPath string, isDir bool) bool {
	if r.dirOnly && !isDir {
		return false
	}
	rel := relPath
	if r.baseDir != "" {
		if relPath != r.baseDir && !strings.HasPrefix(relPath, r.baseDir+"/") {
			return false
		}
		rel = strings.TrimPrefix(strings.TrimPrefix(relPath, r.baseDir), "/")
	}
	if r.anchored {
		return matchSegs(strings.Split(r.pattern, "/"), strings.Split(rel, "/"))
	}
	// Unanchored: match against the basename, or any suffix of segments
	// when the pattern has multiple segments (contains / handled above,
	// so this is a single segment).
	base := rel
	if i := strings.LastIndex(rel, "/"); i >= 0 {
		base = rel[i+1:]
	}
	return wildcardMatch(r.pattern, base)
}

func matchSegs(pattern, path []string) bool {
	if len(pattern) == 0 {
		return len(path) == 0
	}
	if pattern[0] == "**" {
		if len(pattern) == 1 {
			return true
		}
		for i := 0; i <= len(path); i++ {
			if matchSegs(pattern[1:], path[i:]) {
				return true
			}
		}
		return false
	}
	if len(path) == 0 {
		return false
	}
	if !wildcardMatch(pattern[0], path[0]) {
		return false
	}
	return matchSegs(pattern[1:], path[1:])
}

// wildcardMatch supports *, ?, and [...] character classes (one segment).
func wildcardMatch(pattern, s string) bool {
	px, sx := 0, 0
	pr, sr := []rune(pattern), []rune(s)
	starP, starS := -1, -1
	for sx < len(sr) {
		if px < len(pr) {
			c := pr[px]
			if c == '*' {
				starP, starS = px, sx
				px++
				continue
			}
			if c == '?' {
				px++
				sx++
				continue
			}
			if c == '[' {
				end := px + 1
				negate := false
				if end < len(pr) && (pr[end] == '!' || pr[end] == '^') {
					negate = true
					end++
				}
				matched := false
				first := true
				for end < len(pr) && (pr[end] != ']' || first) {
					first = false
					if end+2 < len(pr) && pr[end+1] == '-' && pr[end+2] != ']' {
						if pr[end] <= sr[sx] && sr[sx] <= pr[end+2] {
							matched = true
						}
						end += 3
						continue
					}
					if pr[end] == sr[sx] {
						matched = true
					}
					end++
				}
				if end < len(pr) && matched != negate {
					px = end + 1
					sx++
					continue
				}
			} else if c == sr[sx] {
				px++
				sx++
				continue
			}
		}
		if starP >= 0 {
			px = starP + 1
			starS++
			sx = starS
			continue
		}
		return false
	}
	for px < len(pr) && pr[px] == '*' {
		px++
	}
	return px == len(pr)
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
