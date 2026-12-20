// Package langprim matches languagePrimitives selector terms.
package langprim

import (
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/selector"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
)

// Match reports whether the languagePrimitives term t matches
// declaration d written in lang.
func Match(t selector.Term, d ir.Declaration, lang string) bool {
	if t.Lang != lang {
		return false
	}
	switch t.Category {
	case "all":
		// matches every declaration
	case "anythingbutfunction":
		// (ts): every category except function. (go):
		// except function and method.
		if d.Primitive == "function" || (lang == "go" && d.Primitive == "method") {
			return false
		}
	case "component":
		if d.Primitive != "function" || !d.Component {
			return false
		}
	default:
		if d.Primitive != t.Category {
			return false
		}
	}
	if t.Exported != nil && d.Exported != *t.Exported {
		return false
	}
	if t.Member != nil && d.Member != *t.Member {
		return false
	}
	return true
}
