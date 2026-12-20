// Package nodematch matches selectors against IR nodes.
package nodematch

import (
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/canon"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/getpath"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/langprim"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/selector"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/selindex"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
)

// Match reports whether sel matches the node nodeID. subjectID is the
// rule subject for relation: terms ("" when unavailable). An id that is
// not a node (an unresolved edge target) matches nothing.
func Match(ix *selindex.Index, sel selector.Selector, nodeID, subjectID string) bool {
	n := ix.Nodes[nodeID]
	if n == nil {
		return false
	}
	for _, t := range sel.Terms {
		if !matchTerm(ix, t, n, subjectID) {
			return false
		}
	}
	return true
}

func matchTerm(ix *selindex.Index, t selector.Term, n *ir.Node, subjectID string) bool {
	switch t.Kind {
	case selector.TermStar:
		return true
	case selector.TermNodeType:
		return n.Type == t.Type
	case selector.TermProp:
		v, ok := getpath.Get(n.Props, t.PropSegs)
		if !ok {
			return false
		}
		return scalarEquals(v, t.PropValue)
	case selector.TermRelation:
		return matchRelation(ix, t.Relation, n.BackboneID, subjectID)
	case selector.TermLangPrim:
		di := ix.NodeDecl[n.BackboneID]
		if di == nil {
			return false
		}
		return langprim.Match(t, di.Decl, di.Lang)
	}
	return false
}

func matchRelation(ix *selindex.Index, rel, nodeID, subjectID string) bool {
	if subjectID == "" {
		subjectID = nodeID
	}
	// Relations are relative to the subject: relation:X matches
	// nodeID when nodeID stands in relation X to the subject — "parent"
	// is the subject's parent along contains edges, and so on.
	switch rel {
	case "self":
		return nodeID == subjectID
	case "parent":
		return containsStr(ix.Parents[subjectID], nodeID)
	case "child":
		return containsStr(ix.Parents[nodeID], subjectID)
	case "ancestor":
		// node is an ancestor of the subject (via contains, any chain).
		return reaches(nodeID, subjectID, ix.Children)
	case "descendant":
		return reaches(subjectID, nodeID, ix.Children)
	case "sibling":
		if nodeID == subjectID {
			return false
		}
		for _, p := range ix.Parents[nodeID] {
			if containsStr(ix.Parents[subjectID], p) {
				return true
			}
		}
		return false
	}
	return false
}

func reaches(from, to string, children map[string][]string) bool {
	seen := map[string]bool{from: true}
	stack := []string{from}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, ch := range children[cur] {
			if ch == to {
				return true
			}
			if !seen[ch] {
				seen[ch] = true
				stack = append(stack, ch)
			}
		}
	}
	return false
}

func containsStr(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// scalarEquals implements prop: matching: a string value
// compares verbatim; numbers, booleans and null compare by their
// canonical JSON against the scalar text.
func scalarEquals(v any, text string) bool {
	if t, ok := v.(string); ok {
		return t == text
	}
	b, err := canon.Marshal(v)
	return err == nil && string(b) == text
}
