// Package propspath parses props paths: paths without a root, such as
// `Entries[0].Route` or `["display name"]`.
package propspath

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Parse parses a props path into segments (string keys and int
// indices). An empty path has no segments.
func Parse(path string) ([]any, error) {
	if path == "" {
		return nil, nil
	}
	segs, err := parseRooted("r." + path)
	if err != nil {
		// The path may start with ["..."] or [n].
		segs2, err2 := parseRooted("r" + path)
		if err2 != nil {
			return nil, err
		}
		return segs2, nil
	}
	return segs, nil
}

// parseRooted parses a rooted path and returns the segments after the
// root.
func parseRooted(s string) ([]any, error) {
	i := 0
	for i < len(s) && isPlainSegChar(s[i]) {
		i++
	}
	if i == 0 {
		return nil, fmt.Errorf("path %q has no root", s)
	}
	var segs []any
	for i < len(s) {
		switch {
		case s[i] == '.':
			i++
			start := i
			for i < len(s) && isPlainSegChar(s[i]) {
				i++
			}
			if i == start {
				return nil, fmt.Errorf("path %q has an empty segment", s)
			}
			segs = append(segs, s[start:i])
		case s[i] == '[':
			// Find closing ] respecting JSON string escapes.
			j := i + 1
			inStr := false
			for j < len(s) {
				if inStr {
					if s[j] == '\\' {
						j++
					} else if s[j] == '"' {
						inStr = false
					}
				} else if s[j] == '"' {
					inStr = true
				} else if s[j] == ']' {
					break
				}
				j++
			}
			if j >= len(s) {
				return nil, fmt.Errorf("path %q has an unterminated bracket segment", s)
			}
			inner := s[i+1 : j]
			if strings.HasPrefix(inner, "\"") {
				var key string
				if err := json.Unmarshal([]byte(inner), &key); err != nil {
					return nil, fmt.Errorf("path %q has an invalid string segment", s)
				}
				segs = append(segs, key)
			} else {
				var idx int
				if _, err := fmt.Sscanf(inner, "%d", &idx); err != nil || !isDecimal(inner) {
					return nil, fmt.Errorf("path %q has an invalid index segment", s)
				}
				segs = append(segs, idx)
			}
			i = j + 1
		default:
			return nil, fmt.Errorf("path %q is malformed at %q", s, s[i:])
		}
	}
	return segs, nil
}

func isDecimal(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func isPlainSegChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
		c == '_' || c == '$' || c == '/' || c == '-'
}
