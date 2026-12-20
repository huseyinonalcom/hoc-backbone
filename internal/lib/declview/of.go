// Package declview builds the cached JSON views of declarations.
package declview

import (
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/irview"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/jsonview"
)

// Of returns the cached view of the declaration with id, or nil. The
// first call builds the views of every declaration.
func Of(ix *irview.Index, id string) map[string]any {
	if ix.DeclViews == nil {
		ix.DeclViews = map[string]any{}
		for i := range ix.Doc.Files {
			f := &ix.Doc.Files[i]
			for j := range f.Declarations {
				d := &f.Declarations[j]
				if _, dup := ix.DeclViews[d.ID]; !dup {
					ix.DeclViews[d.ID] = jsonview.Of(*d)
				}
			}
		}
	}
	v, _ := ix.DeclViews[id].(map[string]any)
	return v
}
