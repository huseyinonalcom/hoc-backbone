// Package maskspec ranks how specifically a mask matches a path.
package maskspec

import (
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/mask"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/maskmatch"
)

// Specificity is the ranking tuple of a mask against a path
// it matches (positions 1–5; config order is applied by the caller).
type Specificity struct {
	LiteralSegments int
	LastSegmentKind int
	AnchoredDepth   int
	LiteralChars    int
	WildcardCount   int
}

// For computes the tuple for filePath, which m must match (exactly or
// as an ancestor directory).
func For(m mask.Mask, filePath string) Specificity {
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
	case last == "**" || !maskmatch.Match(m, filePath):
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
