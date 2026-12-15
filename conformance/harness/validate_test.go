package harness

// Subset JSON-Schema validator for the generated schema/*.json
// documents (§24: every artifact validated against the schemas).
// Supports the constructs schemaemit emits: $ref (local $defs),
// anyOf, type, enum, const, properties, required,
// additionalProperties (false or a schema), items (schema or
// false), prefixItems, minItems, maxItems. "format" is ignored.

import (
	"fmt"
	"strings"
)

type schemaValidator struct {
	roots map[string]any // schema file name -> root document
}

func (v *schemaValidator) validate(docName string, inst any) []string {
	root, ok := v.roots[docName]
	if !ok {
		return []string{fmt.Sprintf("no schema %s", docName)}
	}
	var errs []string
	v.check(root, root, inst, "$", &errs)
	return errs
}

func (v *schemaValidator) resolve(root, schema map[string]any) map[string]any {
	for {
		ref, ok := schema["$ref"].(string)
		if !ok {
			return schema
		}
		if !strings.HasPrefix(ref, "#/$defs/") {
			return schema
		}
		defs, _ := root["$defs"].(map[string]any)
		next, _ := defs[strings.TrimPrefix(ref, "#/$defs/")].(map[string]any)
		if next == nil {
			return schema
		}
		schema = next
	}
}

func (v *schemaValidator) check(root, schemaAny any, inst any, path string, errs *[]string) {
	schema, _ := schemaAny.(map[string]any)
	if schema == nil {
		return
	}
	rootMap, _ := root.(map[string]any)
	schema = v.resolve(rootMap, schema)
	if anyOf, ok := schema["anyOf"].([]any); ok {
		for _, sub := range anyOf {
			var subErrs []string
			v.check(root, sub, inst, path, &subErrs)
			if len(subErrs) == 0 {
				return
			}
		}
		*errs = append(*errs, fmt.Sprintf("%s: matches no anyOf branch", path))
		return
	}
	if c, ok := schema["const"]; ok {
		if !jsonEqual(c, inst) {
			*errs = append(*errs, fmt.Sprintf("%s: %v != const %v", path, inst, c))
		}
		return
	}
	if enum, ok := schema["enum"].([]any); ok {
		for _, e := range enum {
			if jsonEqual(e, inst) {
				return
			}
		}
		*errs = append(*errs, fmt.Sprintf("%s: %v not in enum %v", path, inst, enum))
		return
	}
	typ, _ := schema["type"].(string)
	switch typ {
	case "string":
		if _, ok := inst.(string); !ok {
			*errs = append(*errs, fmt.Sprintf("%s: %T is not a string", path, inst))
		}
	case "boolean":
		if _, ok := inst.(bool); !ok {
			*errs = append(*errs, fmt.Sprintf("%s: %T is not a boolean", path, inst))
		}
	case "integer":
		switch n := inst.(type) {
		case float64:
			if n != float64(int64(n)) {
				*errs = append(*errs, fmt.Sprintf("%s: %v is not an integer", path, n))
			}
		default:
			*errs = append(*errs, fmt.Sprintf("%s: %T is not an integer", path, inst))
		}
	case "number":
		if _, ok := inst.(float64); !ok {
			*errs = append(*errs, fmt.Sprintf("%s: %T is not a number", path, inst))
		}
	case "null":
		if inst != nil {
			*errs = append(*errs, fmt.Sprintf("%s: %v is not null", path, inst))
		}
	case "array":
		arr, ok := inst.([]any)
		if !ok {
			*errs = append(*errs, fmt.Sprintf("%s: %T is not an array", path, inst))
			return
		}
		if min, ok := schema["minItems"].(float64); ok && float64(len(arr)) < min {
			*errs = append(*errs, fmt.Sprintf("%s: %d items < minItems %v", path, len(arr), min))
		}
		if max, ok := schema["maxItems"].(float64); ok && float64(len(arr)) > max {
			*errs = append(*errs, fmt.Sprintf("%s: %d items > maxItems %v", path, len(arr), max))
		}
		prefix, _ := schema["prefixItems"].([]any)
		items := schema["items"]
		for i, el := range arr {
			p := fmt.Sprintf("%s[%d]", path, i)
			if i < len(prefix) {
				v.check(root, prefix[i], el, p, errs)
				continue
			}
			switch it := items.(type) {
			case bool:
				if !it {
					*errs = append(*errs, fmt.Sprintf("%s: unexpected item (items:false)", p))
				}
			case map[string]any:
				v.check(root, it, el, p, errs)
			}
		}
	case "object":
		obj, ok := inst.(map[string]any)
		if !ok {
			*errs = append(*errs, fmt.Sprintf("%s: %T is not an object", path, inst))
			return
		}
		props, _ := schema["properties"].(map[string]any)
		if req, ok := schema["required"].([]any); ok {
			for _, r := range req {
				if name, _ := r.(string); name != "" {
					if _, present := obj[name]; !present {
						*errs = append(*errs, fmt.Sprintf("%s: missing required %q", path, name))
					}
				}
			}
		}
		addl := schema["additionalProperties"]
		for k, val := range obj {
			p := path + "." + k
			if ps, ok := props[k]; ok {
				v.check(root, ps, val, p, errs)
				continue
			}
			switch ad := addl.(type) {
			case bool:
				if !ad {
					*errs = append(*errs, fmt.Sprintf("%s: additional property %q", path, k))
				}
			case map[string]any:
				v.check(root, ad, val, p, errs)
			}
		}
	}
}

func jsonEqual(a, b any) bool {
	switch av := a.(type) {
	case nil:
		return b == nil
	case bool:
		bv, ok := b.(bool)
		return ok && av == bv
	case float64:
		bv, ok := b.(float64)
		return ok && av == bv
	case string:
		bv, ok := b.(string)
		return ok && av == bv
	default:
		return false
	}
}
