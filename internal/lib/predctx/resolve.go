// Package predctx resolves predicate paths against a root-value
// environment.
package predctx

import "github.com/huseyinonalcom/hoc-backbone/internal/lib/predpath"

// Context is the root-value environment for one predicate evaluation.
// Deref resolves the ref of a ref or node $expr to the view a path
// continues on; nil follows nothing.
type Context struct {
	Roots map[string]any // present roots only
	Deref func(ref, seg string) (map[string]any, bool)
}

// Resolve reads a path ("root.seg[0][\"a.b\"]") in c.
func Resolve(c *Context, path string) (any, bool, error) {
	root, segs, err := predpath.Parse(path)
	if err != nil {
		return nil, false, err
	}
	v, ok := c.Roots[root]
	if !ok {
		return nil, false, nil
	}
	// Aggregate list roots (caller.* and friends): the
	// stored value is the list of node views; count/ids/nodeType
	// aggregate, any other segments fan out over the elements like a
	// plain segment on any array does.
	if root == "rule" {
		m, isMap := v.(map[string]any)
		if !isMap || len(segs) == 0 {
			return nil, false, nil
		}
		if segs[0] == "id" {
			if len(segs) != 1 {
				return nil, false, nil
			}
			return m["id"], m["id"] != nil, nil
		}
		if segs[0] != "subjects" {
			return nil, false, nil
		}
		list, isList := m["subjects"].([]any)
		if !isList {
			return nil, false, nil
		}
		return resolveAggList(c, list, segs[1:])
	}
	if root == "caller" {
		if list, isList := v.([]any); isList {
			return resolveAggList(c, list, segs)
		}
	}
	return walkSegs(c, v, segs)
}

// walkSegs reads segs below v. A string segment that is not a key of
// a ref or node $expr continues on the view of the $expr's target.
func walkSegs(c *Context, v any, segs []any) (any, bool, error) {
	for i, seg := range segs {
		switch s := seg.(type) {
		case string:
			if arr, isArr := v.([]any); isArr {
				return fanOut(c, arr, segs[i:])
			}
			m, isMap := v.(map[string]any)
			if !isMap {
				return nil, false, nil
			}
			next, present := m[s]
			if !present {
				target, ok := follow(c, m, s)
				if !ok {
					return nil, false, nil
				}
				if next, present = target[s]; !present {
					return nil, false, nil
				}
			}
			v = next
		case int:
			arr, isArr := v.([]any)
			if !isArr || s < 0 || s >= len(arr) {
				return nil, false, nil
			}
			v = arr[s]
		}
	}
	return v, true, nil
}

// follow returns the view a ref or node $expr points at, for a segment
// the $expr itself does not have.
func follow(c *Context, m map[string]any, seg string) (map[string]any, bool) {
	if c.Deref == nil {
		return nil, false
	}
	kind, _ := m["$expr"].(string)
	if kind != "ref" && kind != "node" {
		return nil, false
	}
	ref, _ := m["ref"].(string)
	if ref == "" {
		return nil, false
	}
	return c.Deref(ref, seg)
}

// resolveAggList resolves the segments after an aggregate list root.
func resolveAggList(c *Context, list []any, segs []any) (any, bool, error) {
	if len(segs) == 0 {
		return list, true, nil
	}
	if key, isStr := segs[0].(string); isStr && key == "count" {
		if len(segs) != 1 {
			return nil, false, nil
		}
		return float64(len(list)), true, nil
	}
	if key, isStr := segs[0].(string); isStr && key == "ids" {
		// Caller aggregates: caller.ids is derived.callers
		// (element views carry backbone-id).
		if len(segs) != 1 {
			return nil, false, nil
		}
		ids := []any{}
		for _, el := range list {
			if m, isMap := el.(map[string]any); isMap {
				if id, isStr := m["backbone-id"].(string); isStr && id != "" {
					ids = append(ids, id)
				}
			}
		}
		if len(list) > 0 && len(ids) == 0 {
			return nil, false, nil
		}
		return ids, true, nil
	}
	if key, isStr := segs[0].(string); isStr && key == "nodeType" {
		if len(segs) != 1 {
			return nil, false, nil
		}
		var common string
		for i, el := range list {
			m, isMap := el.(map[string]any)
			if !isMap {
				return nil, false, nil
			}
			t, isStr := m["type"].(string)
			if !isStr || t == "" {
				return nil, false, nil
			}
			if i == 0 {
				common = t
			} else if t != common {
				return nil, false, nil
			}
		}
		if len(list) == 0 {
			return nil, false, nil
		}
		return common, true, nil
	}
	return fanOut(c, list, segs)
}

// fanOut resolves segs on every element of list. Elements on which
// the path does not resolve are omitted, array results are flattened
// one level, and a path that resolves on no element is not present.
func fanOut(c *Context, list []any, segs []any) (any, bool, error) {
	var out []any
	for _, el := range list {
		v, present, _ := walkSegs(c, el, segs)
		if !present {
			continue
		}
		if arr, isArr := v.([]any); isArr {
			out = append(out, arr...)
		} else {
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		return nil, false, nil
	}
	return out, true, nil
}
