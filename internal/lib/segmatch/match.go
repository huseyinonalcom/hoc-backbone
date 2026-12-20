// Package segmatch matches a segmented pattern against a segmented
// path: `**` as a whole segment matches zero or more segments, and
// `*` inside a segment matches any run within that segment.
package segmatch

// Match reports whether pattern matches the whole of path.
func Match(pattern, path []string) bool {
	if len(pattern) == 0 {
		return len(path) == 0
	}
	if pattern[0] == "**" {
		for i := 0; i <= len(path); i++ {
			if Match(pattern[1:], path[i:]) {
				return true
			}
		}
		return false
	}
	if len(path) == 0 {
		return false
	}
	if !segmentMatch(pattern[0], path[0]) {
		return false
	}
	return Match(pattern[1:], path[1:])
}

// segmentMatch is fnmatch for one segment: * matches any run,
// every other rune (including a literal ?) matches itself.
// mask.Compile rejects ? outright; this stays total for direct calls.
func segmentMatch(pattern, s string) bool {
	px, sx, starP, starS := 0, 0, -1, -1
	pr, sr := []rune(pattern), []rune(s)
	for sx < len(sr) {
		if px < len(pr) && pr[px] == sr[sx] {
			px++
			sx++
		} else if px < len(pr) && pr[px] == '*' {
			starP, starS = px, sx
			px++
		} else if starP >= 0 {
			px = starP + 1
			starS++
			sx = starS
		} else {
			return false
		}
	}
	for px < len(pr) && pr[px] == '*' {
		px++
	}
	return px == len(pr)
}
