package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/canon"
	"github.com/huseyinonalcom/hoc-backbone/internal/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/mask"
)

// predContext is the root-value environment for one predicate evaluation (§13.5).
type predContext struct {
	roots map[string]any // present roots only
}

func newPredContext() *predContext {
	return &predContext{roots: map[string]any{}}
}

func (c *predContext) set(root string, v any) {
	if v != nil {
		c.roots[root] = v
	}
}

// resolvePath reads a §13.5 path ("root.seg[0][\"a.b\"]") in the context.
func (c *predContext) resolvePath(path string) (any, bool, error) {
	root, segs, err := parsePredPath(path)
	if err != nil {
		return nil, false, err
	}
	v, ok := c.roots[root]
	if !ok {
		return nil, false, nil
	}
	// Aggregate list roots (§13.5.1 caller, §13.5.3 rule.subjects): the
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
		return resolveAggList(list, segs[1:])
	}
	if root == "caller" {
		if list, isList := v.([]any); isList {
			return resolveAggList(list, segs)
		}
	}
	return walkSegs(v, segs)
}

func walkSegs(v any, segs []any) (any, bool, error) {
	for i, seg := range segs {
		switch s := seg.(type) {
		case string:
			if arr, isArr := v.([]any); isArr {
				return fanOut(arr, segs[i:])
			}
			m, isMap := v.(map[string]any)
			if !isMap {
				return nil, false, nil
			}
			next, present := m[s]
			if !present {
				return nil, false, nil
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

// resolveAggList resolves the segments after an aggregate list root.
func resolveAggList(list []any, segs []any) (any, bool, error) {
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
		// §13.5 caller aggregates: caller.ids is derived.callers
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
	return fanOut(list, segs)
}

// fanOut resolves segs on every element of list. Elements on which
// the path does not resolve are omitted, array results are flattened
// one level, and a path that resolves on no element is not present.
func fanOut(list []any, segs []any) (any, bool, error) {
	var out []any
	for _, el := range list {
		v, present, _ := walkSegs(el, segs)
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

// parsePredPath parses a §13.5 path into root + segments (string or int).
func parsePredPath(path string) (string, []any, error) {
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

var knownOps = map[string]bool{
	"exists": true, "notExists": true, "equals": true, "notEquals": true,
	"in": true, "notIn": true, "matches": true,
	"lt": true, "lte": true, "gt": true, "gte": true, "contains": true,
	"containsOnce": true,
}

// validatePredicate checks a predicate tree for one context (§13.5).
// Exactly one form is present in a valid predicate: allOf, anyOf,
// not, or a leaf comparison. An empty allOf/anyOf is present (and
// evaluates true/false respectively, §13.5 via evalPredicate).
// Literal values compared with a node type path must be names of
// known node types; anything else could never match.
func validatePredicate(p *config.Predicate, allowedRoots, knownTypes map[string]bool) error {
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
			if err := validatePredicate(&p.AllOf[i], allowedRoots, knownTypes); err != nil {
				return err
			}
		}
		return nil
	}
	if p.AnyOf != nil {
		for i := range p.AnyOf {
			if err := validatePredicate(&p.AnyOf[i], allowedRoots, knownTypes); err != nil {
				return err
			}
		}
		return nil
	}
	if p.Not != nil {
		return validatePredicate(p.Not, allowedRoots, knownTypes)
	}
	root, segs, err := parsePredPath(p.Operand)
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
					rroot, _, err := parsePredPath(ref)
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

// evalPredicate evaluates p in ctx. Type mismatches make comparisons false.
func evalPredicate(p *config.Predicate, ctx *predContext) bool {
	if p == nil {
		return true
	}
	if p.AllOf != nil {
		for i := range p.AllOf {
			if !evalPredicate(&p.AllOf[i], ctx) {
				return false
			}
		}
		return true
	}
	if p.AnyOf != nil {
		for i := range p.AnyOf {
			if evalPredicate(&p.AnyOf[i], ctx) {
				return true
			}
		}
		return false
	}
	if p.Not != nil {
		return !evalPredicate(p.Not, ctx)
	}
	operand, present, err := ctx.resolvePath(p.Operand)
	if err != nil {
		return false
	}
	// Right-hand side: literal value or $ref.
	var rhs any
	rhsPresent := true
	if len(p.Value) > 0 {
		var v any
		if err := json.Unmarshal(p.Value, &v); err != nil {
			return false
		}
		if m, isMap := v.(map[string]any); isMap && len(m) == 1 {
			if ref, isRef := m["$ref"].(string); isRef {
				rv, rpresent, rerr := ctx.resolvePath(ref)
				if rerr != nil || !rpresent {
					rhsPresent = false
				} else {
					rhs = rv
				}
			} else {
				rhs = v
			}
		} else {
			rhs = v
		}
	}
	switch p.Op {
	case "exists":
		return present
	case "notExists":
		return !present
	case "equals":
		return present && rhsPresent && deepEqual(operand, rhs)
	case "notEquals":
		return present && rhsPresent && !deepEqual(operand, rhs)
	case "in":
		if !present {
			return false
		}
		arr, isArr := rhs.([]any)
		if !isArr {
			return false
		}
		for _, el := range arr {
			if deepEqual(operand, el) {
				return true
			}
		}
		return false
	case "notIn":
		if !present {
			return false
		}
		arr, isArr := rhs.([]any)
		if !isArr {
			return false
		}
		for _, el := range arr {
			if deepEqual(operand, el) {
				return false
			}
		}
		return true
	case "matches":
		s, isStr := operand.(string)
		if !present || !isStr {
			return false
		}
		m, isMap := rhs.(map[string]any)
		if !isMap {
			return false
		}
		if re, isRe := m["regex"].(string); isRe {
			compiled, err := regexp.Compile(re)
			if err != nil {
				return false
			}
			return compiled.MatchString(s)
		}
		if glob, isGlob := m["glob"].(string); isGlob {
			mk, err := mask.Compile(glob)
			if err != nil {
				return false
			}
			return mk.Match(s) || mk.PrefixMatch(s)
		}
		return false
	case "lt", "lte", "gt", "gte":
		a, aok := toNumber(operand)
		b, bok := toNumber(rhs)
		if !present || !rhsPresent || !aok || !bok {
			return false
		}
		switch p.Op {
		case "lt":
			return a < b
		case "lte":
			return a <= b
		case "gt":
			return a > b
		default:
			return a >= b
		}
	case "containsOnce":
		if !present || !rhsPresent {
			return false
		}
		arr, isArr := operand.([]any)
		if !isArr {
			return false
		}
		count := 0
		for _, el := range arr {
			if deepEqual(el, rhs) {
				count++
			}
		}
		return count == 1
	case "contains":
		if !present || !rhsPresent {
			return false
		}
		switch c := operand.(type) {
		case []any:
			for _, el := range c {
				if deepEqual(el, rhs) {
					return true
				}
			}
			return false
		case string:
			sub, isStr := rhs.(string)
			return isStr && strings.Contains(c, sub)
		case map[string]any:
			k, isStr := rhs.(string)
			if !isStr {
				return false
			}
			_, ok := c[k]
			return ok
		}
		return false
	}
	return false
}

func toNumber(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	}
	return 0, false
}

func deepEqual(a, b any) bool {
	ab, err1 := canon.Marshal(a)
	bb, err2 := canon.Marshal(b)
	if err1 != nil || err2 != nil {
		return false
	}
	return bytes.Equal(ab, bb)
}

// canonicalJSON renders a value as canonical JSON (§13.6 {value:…}).
func canonicalJSON(v any) string {
	b, err := canon.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(b)
}
