// Package mask implements §13.7.1 masks, §13.7.2 specificity, and the
// §13.4 id globs. Masks are slash-separated paths matched against
// repo-relative slash paths; `*` and `?` never cross `/`, and `**` as a
// whole segment matches zero or more segments.
package mask

import (
	"fmt"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// Mask is a compiled §13.7.1 mask.
type Mask struct {
	Raw      string
	Segments []string
}

// Compile validates and compiles one mask.
func Compile(raw string) (Mask, error) {
	if raw == "" {
		return Mask{}, fmt.Errorf("empty mask")
	}
	if strings.Contains(raw, "\\") {
		return Mask{}, fmt.Errorf("mask %q contains a backslash", raw)
	}
	if strings.HasPrefix(raw, "/") {
		return Mask{}, fmt.Errorf("mask %q is absolute", raw)
	}
	segs := strings.Split(raw, "/")
	for _, s := range segs {
		if s == "" {
			return Mask{}, fmt.Errorf("mask %q has an empty segment", raw)
		}
		if s == ".." {
			return Mask{}, fmt.Errorf("mask %q contains a .. segment", raw)
		}
		if strings.Contains(s, "**") && s != "**" {
			return Mask{}, fmt.Errorf("mask %q has ** inside a segment", raw)
		}
		// §13.7.1: only * and ** are wildcards; character classes,
		// braces, negation and ? are not supported.
		if i := strings.IndexAny(s, "?[]{}"); i >= 0 {
			return Mask{}, fmt.Errorf("mask %q uses unsupported character %q", raw, s[i])
		}
	}
	return Mask{Raw: raw, Segments: segs}, nil
}

// NormalizeDirectoryMask applies §13.7.1 directory-entry
// normalisation: NFC, and a slashless wildcard mask becomes
// **/<mask>. Output masks are never normalised.
func NormalizeDirectoryMask(raw string) string {
	m := norm.NFC.String(raw)
	if !strings.Contains(m, "/") && strings.Contains(m, "*") {
		m = "**/" + m
	}
	return m
}

// Match reports whether the mask matches the whole slash path.
func (m Mask) Match(path string) bool {
	return matchSegments(m.Segments, strings.Split(path, "/"))
}

func matchSegments(pattern, path []string) bool {
	if len(pattern) == 0 {
		return len(path) == 0
	}
	if pattern[0] == "**" {
		for i := 0; i <= len(path); i++ {
			if matchSegments(pattern[1:], path[i:]) {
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
	return matchSegments(pattern[1:], path[1:])
}

// segmentMatch is fnmatch for one segment: * matches any run,
// every other rune (including a literal ?) matches itself.
// Compile rejects ? outright; this stays total for direct calls.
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

// PrefixMatch reports whether the mask matches the file path itself or
// any ancestor directory of it (directory-entry semantics, §13.7.2).
func (m Mask) PrefixMatch(filePath string) bool {
	segs := strings.Split(filePath, "/")
	for i := 1; i <= len(segs); i++ {
		if m.Match(strings.Join(segs[:i], "/")) {
			return true
		}
	}
	return false
}

// Specificity is the §13.7.2 ranking tuple of a mask against a path
// it matches (positions 1–5; config order is applied by the caller).
type Specificity struct {
	LiteralSegments int
	LastSegmentKind int
	AnchoredDepth   int
	LiteralChars    int
	WildcardCount   int
}

// SpecificityFor computes the §13.7.2 tuple for filePath, which the
// mask must match (exactly or as an ancestor directory).
func (m Mask) SpecificityFor(filePath string) Specificity {
	var sp Specificity
	sp.AnchoredDepth = 1249
	for i, s := range m.Segments {
		if s == "**" {
			if sp.AnchoredDepth == 1249 {
				sp.AnchoredDepth = i
			}
			sp.WildcardCount++
			continue
		}
		if !strings.Contains(s, "*") {
			sp.LiteralSegments++
		}
		sp.WildcardCount += strings.Count(s, "*")
		for _, r := range s {
			if r != '*' {
				sp.LiteralChars++
			}
		}
	}
	if len(m.Segments) > 1 {
		sp.LiteralChars += len(m.Segments) - 1 // '/' separators
	}
	last := m.Segments[len(m.Segments)-1]
	switch {
	case last == "**" || !m.Match(filePath):
		// Last segment is **, or the mask matched only an ancestor.
		sp.LastSegmentKind = 0
	case !strings.Contains(last, "*"):
		sp.LastSegmentKind = 3
	default:
		hasLiteral := false
		for _, r := range last {
			if r != '*' {
				hasLiteral = true
			}
		}
		if hasLiteral {
			sp.LastSegmentKind = 2
		} else {
			sp.LastSegmentKind = 1
		}
	}
	return sp
}

// GlobMatch matches an §13.4 id glob: segments split on '.' and '~', '*'
// matches one segment (with in-segment wildcards), '**' zero or more.
func GlobMatch(pattern, id string) bool {
	return matchSegments(splitID(pattern), splitID(id))
}

func splitID(id string) []string {
	return strings.FieldsFunc(id, func(r rune) bool { return r == '.' || r == '~' })
}
