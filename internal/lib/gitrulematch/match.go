// Package gitrulematch matches one .gitignore rule against a path.
package gitrulematch

import (
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/model/gitrule"
)

// Match reports whether r's pattern matches relPath (a repo-relative
// slash path), ignoring r.Negate. isDir affects directory-only rules.
func Match(r gitrule.Rule, relPath string, isDir bool) bool {
	if r.DirOnly && !isDir {
		return false
	}
	rel := relPath
	if r.BaseDir != "" {
		if relPath != r.BaseDir && !strings.HasPrefix(relPath, r.BaseDir+"/") {
			return false
		}
		rel = strings.TrimPrefix(strings.TrimPrefix(relPath, r.BaseDir), "/")
	}
	if r.Anchored {
		return matchSegs(strings.Split(r.Pattern, "/"), strings.Split(rel, "/"))
	}
	// Unanchored patterns are a single segment (a slash anchors), so
	// they match the basename.
	base := rel
	if i := strings.LastIndex(rel, "/"); i >= 0 {
		base = rel[i+1:]
	}
	return wildcardMatch(r.Pattern, base)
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
