// Package predeval evaluates config predicates.
package predeval

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/canon"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/mask"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/maskprefix"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/predctx"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
)

// Eval evaluates p in ctx. Type mismatches make comparisons false.
func Eval(p *config.Predicate, ctx *predctx.Context) bool {
	if p == nil {
		return true
	}
	if p.AllOf != nil {
		for i := range p.AllOf {
			if !Eval(&p.AllOf[i], ctx) {
				return false
			}
		}
		return true
	}
	if p.AnyOf != nil {
		for i := range p.AnyOf {
			if Eval(&p.AnyOf[i], ctx) {
				return true
			}
		}
		return false
	}
	if p.Not != nil {
		return !Eval(p.Not, ctx)
	}
	operand, present, err := predctx.Resolve(ctx, p.Operand)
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
				rv, rpresent, rerr := predctx.Resolve(ctx, ref)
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
			return maskprefix.Match(mk, s)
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
