// Package fileview builds the cached JSON view of a file entry.
package fileview

import (
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/irview"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/jsonview"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
)

// Of returns the cached JSON view of f.
func Of(ix *irview.Index, f *ir.FileEntry) map[string]any {
	if f == nil {
		return nil
	}
	if v, ok := ix.FileViews[f.Path]; ok {
		return v
	}
	v := jsonview.Of(*f)
	ix.FileViews[f.Path] = v
	return v
}
