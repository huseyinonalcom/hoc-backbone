package generate

import (
	"sort"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/irview"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/nodematch"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/predctx"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/predpath"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/selector"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/selindex"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
)

// genEnv is the final IR indexed for subject matching and node
// contexts, with the same views and reference following as rules.
type genEnv struct {
	doc   *ir.IR
	ix    *irview.Index
	sel   *selindex.Index
	known map[string]bool // lowered node type names
}

func newGenEnv(doc *ir.IR, cfg *config.Config) *genEnv {
	v := &genEnv{doc: doc, ix: irview.Build(doc), sel: selindex.Build(doc), known: map[string]bool{}}
	for t := range cfg.NodeTypes {
		v.known[t] = true
	}
	return v
}

// subjects returns the nodes matching subject (every node when nil),
// in (file, range.start, backbone-id) order.
func (v *genEnv) subjects(subject *config.Subject) ([]*ir.Node, error) {
	var sels []selector.Selector
	if subject != nil {
		raws := subject.Many
		if subject.One != "" || raws == nil {
			raws = []string{subject.One}
		}
		for _, raw := range raws {
			sel, err := selector.Compile(raw, selector.CtxNodeSubject, selector.Options{KnownTypes: v.known})
			if err != nil {
				return nil, err
			}
			sels = append(sels, sel)
		}
	}
	var nodes []*ir.Node
	for i := range v.doc.Nodes {
		n := &v.doc.Nodes[i]
		if matchesAny(v.sel, sels, n.BackboneID) {
			nodes = append(nodes, n)
		}
	}
	sort.SliceStable(nodes, func(i, j int) bool {
		a, b := nodes[i], nodes[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Range.Start != b.Range.Start {
			s, t := a.Range.Start, b.Range.Start
			return s[0] < t[0] || (s[0] == t[0] && s[1] < t[1])
		}
		return a.BackboneID < b.BackboneID
	})
	return nodes, nil
}

func matchesAny(ix *selindex.Index, sels []selector.Selector, id string) bool {
	if len(sels) == 0 {
		return true
	}
	for _, s := range sels {
		if nodematch.Match(ix, s, id, id) {
			return true
		}
	}
	return false
}

// withRoot returns a copy of ctx with root bound to val; a nil val
// removes it.
func withRoot(ctx *predctx.Context, root string, val any) *predctx.Context {
	out := &predctx.Context{Roots: make(map[string]any, len(ctx.Roots)+1), Deref: ctx.Deref}
	for k, v := range ctx.Roots {
		out.Roots[k] = v
	}
	if val == nil {
		delete(out.Roots, root)
	} else {
		out.Roots[root] = val
	}
	return out
}

// pathRoot parses a path and returns its root.
func pathRoot(path string) (string, error) {
	root, _, err := predpath.Parse(path)
	return root, err
}
