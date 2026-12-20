// Package callerviews builds the cached caller-view list of a node.
package callerviews

import (
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/irview"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/nodeview"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
)

// Of returns the views of every caller of n (derived.callers.ids), in
// order; never nil.
func Of(ix *irview.Index, n *ir.Node) []any {
	if n == nil {
		return []any{}
	}
	if v, ok := ix.CallerViews[n.BackboneID]; ok {
		return v
	}
	out := []any{}
	for _, id := range n.Derived.Callers.IDs {
		if cn, ok := ix.Nodes[id]; ok && cn != nil {
			out = append(out, nodeview.Of(ix, cn))
		}
	}
	ix.CallerViews[n.BackboneID] = out
	return out
}
