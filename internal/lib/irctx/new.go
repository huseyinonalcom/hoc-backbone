// Package irctx creates predicate contexts over an IR document.
package irctx

import (
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/declview"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/irview"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/nodeview"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/predctx"
)

// New is an empty context whose paths follow references through the
// views of ix: the node when the ref names one that has the segment,
// else the declaration of that id.
func New(ix *irview.Index) *predctx.Context {
	return &predctx.Context{
		Roots: map[string]any{},
		Deref: func(ref, seg string) (map[string]any, bool) {
			var nv map[string]any
			if n, ok := ix.Nodes[ref]; ok && n != nil {
				nv = nodeview.Of(ix, n)
				if _, has := nv[seg]; has {
					return nv, true
				}
			}
			if d := declview.Of(ix, ref); d != nil {
				return d, true
			}
			if nv != nil {
				return nv, true
			}
			return nil, false
		},
	}
}
