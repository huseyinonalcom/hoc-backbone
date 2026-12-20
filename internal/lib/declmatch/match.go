// Package declmatch matches selectors against declarations.
package declmatch

import (
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/langprim"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/nodematch"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/selector"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/selindex"
)

// Match reports whether sel matches a declaration. Node terms
// evaluate on its node. subjectID is only used by call-form
// contexts when the declaration subject is a node declaration.
func Match(ix *selindex.Index, sel selector.Selector, dv selector.DeclView, subjectID string) bool {
	for _, t := range sel.Terms {
		if !matchTerm(ix, t, dv, subjectID) {
			return false
		}
	}
	return true
}

func matchTerm(ix *selindex.Index, t selector.Term, dv selector.DeclView, subjectID string) bool {
	switch t.Kind {
	case selector.TermStar:
		return true
	case selector.TermLangPrim:
		return langprim.Match(t, dv.Decl, dv.Language)
	}
	// Node terms evaluate on the node this declaration is part of.
	if dv.BackboneID == "" {
		return false
	}
	if subjectID == "" {
		subjectID = dv.BackboneID
	}
	return nodematch.Match(ix, selector.Selector{Terms: []selector.Term{t}}, dv.BackboneID, subjectID)
}
