// Package predpath parses predicate paths.
package predpath

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Parse splits a predicate path ("root.seg[0][\"a.b\"]") into its root
// and segments (string or int).
func Parse(path string) (string, []any, error) {
	if path == "" {
		return "", nil, fmt.Errorf("empty path")
	}
	i := 0
	isPlain := func(ch byte) bool {
		return ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' ||
			ch == '_' || ch == '$' || ch == '/' || ch == '-'
	}
	start := i
	for i < len(path) && isPlain(path[i]) {
		i++
	}
	root := path[start:i]
	if root == "" {
		return "", nil, fmt.Errorf("path %q has no root", path)
	}
	var segs []any
	for i < len(path) {
		switch path[i] {
		case '.':
			i++
			s := i
			for i < len(path) && isPlain(path[i]) {
				i++
			}
			if s == i {
				return "", nil, fmt.Errorf("path %q has an empty segment", path)
			}
			segs = append(segs, path[s:i])
		case '[':
			// Find closing ] respecting JSON string.
			j := i + 1
			inStr := false
			for j < len(path) {
				if inStr {
					if path[j] == '\\' {
						j++
					} else if path[j] == '"' {
						inStr = false
					}
				} else if path[j] == '"' {
					inStr = true
				} else if path[j] == ']' {
					break
				}
				j++
			}
			if j >= len(path) {
				return "", nil, fmt.Errorf("path %q has an unclosed bracket", path)
			}
			inner := strings.TrimSpace(path[i+1 : j])
			if strings.HasPrefix(inner, `"`) {
				var s string
				if err := json.Unmarshal([]byte(inner), &s); err != nil {
					return "", nil, fmt.Errorf("path %q: bad bracket string: %v", path, err)
				}
				segs = append(segs, s)
			} else {
				n, err := strconv.Atoi(inner)
				if err != nil {
					return "", nil, fmt.Errorf("path %q: bad bracket index %q", path, inner)
				}
				segs = append(segs, n)
			}
			i = j + 1
		default:
			return "", nil, fmt.Errorf("path %q: unexpected character %q", path, path[i])
		}
	}
	return root, segs, nil
}
