// Package getpath reads a parsed path out of plain JSON values.
package getpath

// Get resolves segments (string keys and int indices) over plain JSON
// values (maps, slices, scalars). The second result is false when any
// step is absent; a stored null exists.
func Get(value any, segs []any) (any, bool) {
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
