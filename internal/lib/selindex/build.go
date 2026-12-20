// Package selindex indexes an IR document for selector matching.
package selindex

import "github.com/huseyinonalcom/hoc-backbone/internal/model/ir"

// DeclInfo is a declaration with the file and language it sits in.
type DeclInfo struct {
	Decl ir.Declaration
	File string
	Lang string
}

// Index is the lookup state the selector matchers read.
type Index struct {
	Nodes    map[string]*ir.Node
	NodeDecl map[string]*DeclInfo // node id -> its declaration
	Parents  map[string][]string  // along resolved contains edges
	Children map[string][]string
}

// Build indexes doc.
func Build(doc *ir.IR) *Index {
	ix := &Index{
		Nodes:    map[string]*ir.Node{},
		NodeDecl: map[string]*DeclInfo{},
		Parents:  map[string][]string{},
		Children: map[string][]string{},
	}
	declByID := map[string]*DeclInfo{}
	for i := range doc.Files {
		f := &doc.Files[i]
		for _, d := range f.Declarations {
			declByID[d.ID] = &DeclInfo{Decl: d, File: f.Path, Lang: f.Language}
		}
	}
	for i := range doc.Nodes {
		n := &doc.Nodes[i]
		ix.Nodes[n.BackboneID] = n
		// Top-level nodes carry their declaration id as backbone-id;
		// nested nodes have no declaration. Prefer the
		// declaration whose BackboneID names this node (the one the
		// node represents); fall back to the id lookup.
		if di, ok := declByID[n.BackboneID]; ok {
			ix.NodeDecl[n.BackboneID] = di
		}
	}
	for _, di := range declByID {
		if di.Decl.BackboneID != "" {
			if _, exists := ix.NodeDecl[di.Decl.BackboneID]; !exists {
				ix.NodeDecl[di.Decl.BackboneID] = di
			}
		}
	}
	for _, e := range doc.Edges {
		if e.Kind == "contains" && !e.Derived.Unresolved {
			ix.Parents[e.To] = append(ix.Parents[e.To], e.From)
			ix.Children[e.From] = append(ix.Children[e.From], e.To)
		}
	}
	return ix
}
