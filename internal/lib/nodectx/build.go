// Package nodectx builds the predicate context of one node.
package nodectx

import (
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/callerviews"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/declview"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/fileview"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/irctx"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/irview"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/nodeview"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/predctx"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/repoview"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
)

// Roots are the roots Build sets.
var Roots = map[string]bool{
	"node": true, "caller": true, "declaration": true, "file": true, "repo": true,
}

// Build is the context of n: node, caller (the view list of every
// caller, set even when empty so caller.count resolves to 0),
// declaration, file and repo.
func Build(ix *irview.Index, n *ir.Node) *predctx.Context {
	ctx := irctx.New(ix)
	ctx.Roots["node"] = nodeview.Of(ix, n)
	ctx.Roots["caller"] = callerviews.Of(ix, n)
	if n != nil {
		if d := declview.Of(ix, n.BackboneID); d != nil {
			ctx.Roots["declaration"] = d
		}
		if f, ok := ix.Files[n.File]; ok {
			ctx.Roots["file"] = fileview.Of(ix, f)
		}
	}
	ctx.Roots["repo"] = repoview.Of(ix.Doc)
	return ctx
}
