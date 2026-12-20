// Package mask compiles directory masks. Masks are slash-separated paths matched against
// repo-relative slash paths; `*` and `?` never cross `/`, and `**` as a
// whole segment matches zero or more segments.
package mask

import (
	"fmt"
	"strings"
)

// Mask is a compiled mask.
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
		// Only * and ** are wildcards; character classes,
		// braces, negation and ? are not supported.
		if i := strings.IndexAny(s, "?[]{}"); i >= 0 {
			return Mask{}, fmt.Errorf("mask %q uses unsupported character %q", raw, s[i])
		}
	}
	return Mask{Raw: raw, Segments: segs}, nil
}
