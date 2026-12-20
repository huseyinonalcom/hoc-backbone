// Package nodeview builds the cached JSON view of a node.
package nodeview

import (
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/irview"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/jsonview"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
)

// Of returns the cached JSON view of n.
func Of(ix *irview.Index, n *ir.Node) map[string]any {
	if n == nil {
		return nil
	}
	if v, ok := ix.NodeViews[n.BackboneID]; ok {
		return v
	}
	v := jsonview.Of(*n)
	ix.NodeViews[n.BackboneID] = v
	return v
}
