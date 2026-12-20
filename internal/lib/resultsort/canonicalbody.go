package resultsort

// canonicalBody strips a decoded JSON document to its
// canonical body: the top-level meta member, every detail member
// in kernel-defined objects, and the messages named there.
// props values, $expr objects, and tag values are user data and
// pass through untouched. The input is not mutated.
func canonicalBody(v any) any {
	if m, ok := v.(map[string]any); ok {
		root := make(map[string]any, len(m))
		for k, val := range m {
			if k != "meta" {
				root[k] = val
			}
		}
		return stripValue(root, false)
	}
	return stripValue(v, false)
}

func stripValue(v any, underToolError bool) any {
	switch c := v.(type) {
	case map[string]any:
		if _, isExpr := c["$expr"]; isExpr {
			return c
		}
		class, _ := c["class"].(string)
		stripMessage := underToolError ||
			class == "brokenCode" || class == "kernelFault" || class == "diagnostic"
		out := make(map[string]any, len(c))
		for k, val := range c {
			switch {
			case k == "detail":
				continue
			case k == "message" && stripMessage:
				continue
			case k == "props" || k == "tags":
				out[k] = val
			case k == "toolError":
				out[k] = stripValue(val, true)
			default:
				out[k] = stripValue(val, false)
			}
		}
		return out
	case []any:
		out := make([]any, len(c))
		for i, el := range c {
			out[i] = stripValue(el, false)
		}
		return out
	default:
		return v
	}
}
