package ir

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf16"
)

// StringLess compares two strings in JCS string order: UTF-16 code units
// (§11.2).
func StringLess(a, b string) bool {
	au := utf16.Encode([]rune(a))
	bu := utf16.Encode([]rune(b))
	for i := 0; i < len(au) && i < len(bu); i++ {
		if au[i] != bu[i] {
			return au[i] < bu[i]
		}
	}
	return len(au) < len(bu)
}

// ParsePath parses a §13.5 path into root and segments (string keys and
// int indices). Segments after the root are returned for GetPath.
func ParsePath(s string) (string, []any, error) {
	i := 0
	start := i
	for i < len(s) && isPlainSegChar(s[i]) {
		i++
	}
	if i == start {
		return "", nil, fmt.Errorf("path %q has no root", s)
	}
	root := s[start:i]
	var segs []any
	for i < len(s) {
		switch {
		case s[i] == '.':
			i++
			start = i
			for i < len(s) && isPlainSegChar(s[i]) {
				i++
			}
			if i == start {
				return "", nil, fmt.Errorf("path %q has an empty segment", s)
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
				return "", nil, fmt.Errorf("path %q has an unterminated bracket segment", s)
			}
			inner := s[i+1 : j]
			if strings.HasPrefix(inner, "\"") {
				var key string
				if err := json.Unmarshal([]byte(inner), &key); err != nil {
					return "", nil, fmt.Errorf("path %q has an invalid string segment", s)
				}
				segs = append(segs, key)
			} else {
				var idx int
				if _, err := fmt.Sscanf(inner, "%d", &idx); err != nil || !isDecimal(inner) {
					return "", nil, fmt.Errorf("path %q has an invalid index segment", s)
				}
				segs = append(segs, idx)
			}
			i = j + 1
		default:
			return "", nil, fmt.Errorf("path %q is malformed at %q", s, s[i:])
		}
	}
	return root, segs, nil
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

// GetPath resolves segments over plain JSON values (maps, slices,
// scalars). The second result is false when any step is absent; a stored
// null exists.
func GetPath(value any, segs []any) (any, bool) {
	cur := value
	for _, seg := range segs {
		switch s := seg.(type) {
		case string:
			m, ok := cur.(map[string]any)
			if !ok {
				return nil, false
			}
			v, ok := m[s]
			if !ok {
				return nil, false
			}
			cur = v
		case int:
			arr, ok := cur.([]any)
			if !ok || s < 0 || s >= len(arr) {
				return nil, false
			}
			cur = arr[s]
		case float64:
			// Wire-decoded indices arrive as float64; integral
			// values address arrays like int segments.
			arr, ok := cur.([]any)
			if !ok || s != float64(int(s)) || int(s) < 0 || int(s) >= len(arr) {
				return nil, false
			}
			cur = arr[int(s)]
		default:
			return nil, false
		}
	}
	return cur, true
}

// GetPropsPath resolves a slot/edge props path (no root) over props.
func GetPropsPath(props any, path string) (any, bool) {
	if path == "" {
		return props, true
	}
	// Props paths have no root: the first segment is a plain segment or
	// bracket. Reuse ParsePath by prefixing a dummy root.
	_, segs, err := ParsePath("r." + path)
	if err != nil {
		// Path may start with ["..."] or [n].
		_, segs2, err2 := ParsePath("r" + path)
		if err2 != nil {
			return nil, false
		}
		segs = segs2
	}
	return GetPath(props, segs)
}

// ParsePropsPath parses a props path into segments (no root).
func ParsePropsPath(path string) ([]any, error) {
	if path == "" {
		return nil, nil
	}
	_, segs, err := ParsePath("r." + path)
	if err != nil {
		_, segs2, err2 := ParsePath("r" + path)
		if err2 != nil {
			return nil, err
		}
		return segs2, nil
	}
	return segs, nil
}
