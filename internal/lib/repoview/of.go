// Package repoview builds the repo root of predicate contexts.
package repoview

import "github.com/huseyinonalcom/hoc-backbone/internal/model/ir"

// Of is the repo view of doc.
func Of(doc *ir.IR) any {
	return map[string]any{
		"derived":   doc.Derived,
		"tags":      doc.Tags,
		"irVersion": doc.IRVersion,
		"meta":      doc.Meta,
	}
}
