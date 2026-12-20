// Package irview indexes an IR document for the JSON views predicates
// read.
package irview

import "github.com/huseyinonalcom/hoc-backbone/internal/model/ir"

// Index holds the lookups and the view caches. Predicate contexts are
// built per edge, so node, file, caller and declaration views are
// computed once and cached here by the view packages.
type Index struct {
	Doc         *ir.IR
	Nodes       map[string]*ir.Node
	Files       map[string]*ir.FileEntry
	NodeViews   map[string]map[string]any
	FileViews   map[string]map[string]any
	CallerViews map[string][]any
	DeclViews   map[string]any // declaration id -> view; nil = unbuilt
}

// Build indexes doc.
func Build(doc *ir.IR) *Index {
	ix := &Index{
		Doc:         doc,
		Nodes:       map[string]*ir.Node{},
		Files:       map[string]*ir.FileEntry{},
		NodeViews:   map[string]map[string]any{},
		FileViews:   map[string]map[string]any{},
		CallerViews: map[string][]any{},
	}
	for i := range doc.Nodes {
		ix.Nodes[doc.Nodes[i].BackboneID] = &doc.Nodes[i]
	}
	for i := range doc.Files {
		ix.Files[doc.Files[i].Path] = &doc.Files[i]
	}
	return ix
}
