// Package predvalidate checks predicate trees against the roots of a
// context and the known node types.
package predvalidate

import (
	"encoding/json"
	"fmt"
	"regexp"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/canon"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/predpath"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
)

var knownOps = map[string]bool{
	"exists": true, "notExists": true, "equals": true, "notEquals": true,
	"in": true, "notIn": true, "matches": true,
	"lt": true, "lte": true, "gt": true, "gte": true, "contains": true,
	"containsOnce": true,
}

// Validate checks a predicate tree for one context.
// Exactly one form is present in a valid predicate: allOf, anyOf,
// not, or a leaf comparison. An empty allOf/anyOf is present (and
// evaluates true/false respectively.5 via evalPredicate).
// Literal values compared with a node type path must be names of
// known node types; anything else could never match.
func Validate(p *config.Predicate, allowedRoots, knownTypes map[string]bool) error {
	if p == nil {
		return nil
	}
	forms := 0
	if p.AllOf != nil {
		forms++
	}
	if p.AnyOf != nil {
		forms++
	}
	if p.Not != nil {
		forms++
	}
	if p.Operand != "" || p.Op != "" {
		forms++
	}
	if forms != 1 {
		return fmt.Errorf("predicate must have exactly one form (allOf, anyOf, not, or a comparison)")
	}
	if p.AllOf != nil {
		for i := range p.AllOf {
			if err := Validate(&p.AllOf[i], allowedRoots, knownTypes); err != nil {
				return err
			}
		}
		return nil
	}
	if p.AnyOf != nil {
		for i := range p.AnyOf {
			if err := Validate(&p.AnyOf[i], allowedRoots, knownTypes); err != nil {
				return err
			}
		}
		return nil
	}
	if p.Not != nil {
		return Validate(p.Not, allowedRoots, knownTypes)
	}
	root, segs, err := predpath.Parse(p.Operand)
	if err != nil {
		return err
	}
	if !allowedRoots[root] {
		return fmt.Errorf("root %q is not available in this context", root)
	}
	if !knownOps[p.Op] {
		return fmt.Errorf("unknown operator %q", p.Op)
	}
	if p.Op == "matches" {
		var v any
		if len(p.Value) > 0 {
			if err := json.Unmarshal(p.Value, &v); err != nil {
				return fmt.Errorf("matches value: %v", err)
			}
		}
		m, ok := v.(map[string]any)
		if !ok || len(m) != 1 {
			return fmt.Errorf("matches value must be {\"regex\": …} or {\"glob\": …}")
		}
		if re, isRe := m["regex"]; isRe {
			s, isStr := re.(string)
			if !isStr {
				return fmt.Errorf("matches regex must be a string")
			}
			if _, err := regexp.Compile(s); err != nil {
				return fmt.Errorf("invalid regex: %v", err)
			}
		} else if _, isGlob := m["glob"]; !isGlob {
			return fmt.Errorf("matches value must be {\"regex\": …} or {\"glob\": …}")
		}
	}
	// $ref value root check.
	if len(p.Value) > 0 {
		var v any
		if err := json.Unmarshal(p.Value, &v); err == nil {
			if m, isMap := v.(map[string]any); isMap && len(m) == 1 {
				if ref, isRef := m["$ref"].(string); isRef {
					rroot, _, err := predpath.Parse(ref)
					if err != nil {
						return err
					}
					if !allowedRoots[rroot] {
						return fmt.Errorf("root %q is not available in this context", rroot)
					}
				}
			}
		}
	}
	if isNodeTypePath(root, segs) {
		return validateNodeTypeValue(p, knownTypes)
	}
	return nil
}

// isNodeTypePath reports whether a path reads node types: the type of
// a single node view, the shared type of the callers, or the types of
// a rule's subjects.
func isNodeTypePath(root string, segs []any) bool {
	is := func(want ...string) bool {
		if len(segs) != len(want) {
			return false
		}
		for i, w := range want {
			if s, ok := segs[i].(string); !ok || s != w {
				return false
			}
		}
		return true
	}
	switch root {
	case "node", "callee", "target":
		return is("type")
	case "caller":
		return is("type") || is("nodeType")
	case "rule":
		return is("subjects", "type")
	}
	return false
}

// validateNodeTypeValue checks the literal value of a comparison on a
// node type path. $ref values and value-less operators are not checked.
func validateNodeTypeValue(p *config.Predicate, knownTypes map[string]bool) error {
	if len(p.Value) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(p.Value, &v); err != nil {
		return nil
	}
	if m, isMap := v.(map[string]any); isMap && len(m) == 1 {
		if _, isRef := m["$ref"]; isRef {
			return nil
		}
	}
	checkName := func(x any) error {
		s, isStr := x.(string)
		if !isStr {
			return fmt.Errorf("%s is compared with %s; node types are compared by name (a nodeTypes leaf or its key)", p.Operand, canonicalJSON(x))
		}
		if !knownTypes[s] {
			return fmt.Errorf("%s is compared with unknown node type %q", p.Operand, s)
		}
		return nil
	}
	switch p.Op {
	case "equals", "notEquals", "contains", "containsOnce":
		return checkName(v)
	case "in", "notIn":
		arr, isArr := v.([]any)
		if !isArr {
			return fmt.Errorf("%s %s needs an array of node type names", p.Operand, p.Op)
		}
		for _, el := range arr {
			if err := checkName(el); err != nil {
				return err
			}
		}
	}
	return nil
}

// canonicalJSON renders a value as canonical JSON.
func canonicalJSON(v any) string {
	b, err := canon.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(b)
}
