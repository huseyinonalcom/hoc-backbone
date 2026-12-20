// Package derive computes the S3 derived facts in place on the IR.
package derive

import (
	"sort"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/declmatch"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/order"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/selector"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/selindex"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/scanset"
)

// Derive fills every applicable derived fact on doc.
func Derive(doc *ir.IR, cfg *config.Config, scanRes *scanset.Result) {
	nodes := map[string]*ir.Node{}
	for i := range doc.Nodes {
		nodes[doc.Nodes[i].BackboneID] = &doc.Nodes[i]
	}
	// Call graph C: resolved call edges only.
	var cEdges []ir.Edge
	for _, e := range doc.Edges {
		if e.Kind == "call" && !e.Derived.Unresolved {
			cEdges = append(cEdges, e)
		}
	}
	callerSet := map[string]map[string]bool{}
	calleeSet := map[string]map[string]bool{}
	for _, e := range cEdges {
		if callerSet[e.To] == nil {
			callerSet[e.To] = map[string]bool{}
		}
		callerSet[e.To][e.From] = true
		if calleeSet[e.From] == nil {
			calleeSet[e.From] = map[string]bool{}
		}
		calleeSet[e.From][e.To] = true
	}
	// SCCs of C (for inCycle) and its condensation DAG (for callDepth).
	cSCC := sccs(nodeIDs(doc), adj(cEdges))
	cCompOf := map[string]int{}
	for i, comp := range cSCC {
		for _, id := range comp {
			cCompOf[id] = i
		}
	}
	cond := map[int]map[int]bool{}
	for _, e := range cEdges {
		a, b := cCompOf[e.From], cCompOf[e.To]
		if a != b {
			if cond[a] == nil {
				cond[a] = map[int]bool{}
			}
			cond[a][b] = true
		}
	}
	depth := longestPaths(cond)
	for i := range doc.Nodes {
		n := &doc.Nodes[i]
		d := &n.Derived
		callerIDs := sortedKeys(callerSet[n.BackboneID])
		calleeIDs := sortedKeys(calleeSet[n.BackboneID])
		d.Callers = ir.Callers{Count: len(callerIDs), IDs: callerIDs}
		d.Callees = ir.LinkIDs{Count: len(calleeIDs), IDs: calleeIDs}
		d.CallDepth = depth[cCompOf[n.BackboneID]]
		comp := cSCC[cCompOf[n.BackboneID]]
		if len(comp) >= 2 {
			d.InCycle = true
			sorted := append([]string(nil), comp...)
			sort.Slice(sorted, func(a, b int) bool { return order.Less(sorted[a], sorted[b]) })
			d.CycleID = sorted[0]
		}
	}

	// Edge facts: indirect applies to edges with a through
	// location, and is true exactly when every location has one
	// (a mixed direct+indirect edge is indirect=false).
	for i := range doc.Edges {
		e := &doc.Edges[i]
		e.Derived.Unresolved = !edgeResolved(e, nodes)
		e.Derived.Indirect = nil
		hasThrough := false
		allThrough := len(e.Locations) > 0
		for _, loc := range e.Locations {
			if len(loc.Through) > 0 {
				hasThrough = true
			} else {
				allThrough = false
			}
		}
		if hasThrough {
			v := allThrough
			e.Derived.Indirect = &v
		}
	}

	deriveFiles(doc, cfg, scanRes)
	derivePackages(doc)
	// Repo facts: counts of files with any error / code error / kernel error.
	var harvestFiles, codeFiles, kernelFiles int
	for _, f := range doc.Files {
		hasErr, hasCode, hasKernel := false, false, false
		for _, e := range f.Errors {
			hasErr = true
			if e.Class == "code" {
				hasCode = true
			}
			if e.Class == "kernel" {
				hasKernel = true
			}
		}
		if hasErr {
			harvestFiles++
		}
		if hasCode {
			codeFiles++
		}
		if hasKernel {
			kernelFiles++
		}
	}
	doc.Derived.HarvestErrorCount = harvestFiles
	doc.Derived.BrokenCodeCount = codeFiles
	doc.Derived.KernelFaultCount = kernelFiles
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(a, b int) bool { return order.Less(out[a], out[b]) })
	return out
}

func deriveFiles(doc *ir.IR, cfg *config.Config, scanRes *scanset.Result) {
	nodesByFile := map[string][]*ir.Node{}
	for i := range doc.Nodes {
		nodesByFile[doc.Nodes[i].File] = append(nodesByFile[doc.Nodes[i].File], &doc.Nodes[i])
	}
	// Governing entry per scanned file (for covered).
	entryOf := map[string]string{}
	if scanRes != nil {
		for _, f := range scanRes.Files {
			entryOf[f.Path] = f.EntryID
		}
	}
	entryByID := map[string]config.DirectoryEntry{}
	if cfg != nil {
		for _, e := range cfg.Directories {
			entryByID[e.ID] = e
		}
	}
	knownTypes := map[string]bool{}
	if cfg != nil {
		for t := range cfg.NodeTypes {
			knownTypes[t] = true
		}
	}
	hasGroups := false
	// Compile canContain selectors per entry once.
	canContainSels := map[string][]selector.Selector{}
	compileFor := func(entryID string) []selector.Selector {
		if s, ok := canContainSels[entryID]; ok {
			return s
		}
		var sels []selector.Selector
		if e, ok := entryByID[entryID]; ok {
			for _, raw := range e.CanContain {
				if sel, err := selector.Compile(raw, selector.CtxDeclSubject, selector.Options{KnownTypes: knownTypes, HasGroups: hasGroups}); err == nil {
					sels = append(sels, sel)
				}
			}
		}
		canContainSels[entryID] = sels
		return sels
	}
	matcher := selindex.Build(doc)
	for i := range doc.Files {
		f := &doc.Files[i]
		d := &f.Derived
		ns := nodesByFile[f.Path]
		d.NodeCount = len(ns)
		if len(ns) > 0 {
			byType := map[string]int{}
			for _, n := range ns {
				byType[n.Type]++
			}
			d.NodesByType = byType
		}
		d.Covered = len(ns) > 0
		if !d.Covered {
			if sels := compileFor(entryOf[f.Path]); len(sels) > 0 {
				for _, decl := range f.Declarations {
					dv := selector.DeclView{Decl: decl, File: f.Path, Language: f.Language, BackboneID: decl.BackboneID}
					for _, sel := range sels {
						if declmatch.Match(matcher, sel, dv, "") {
							d.Covered = true
							break
						}
					}
					if d.Covered {
						break
					}
				}
			}
		}
		for _, e := range f.Errors {
			d.HarvestError = true
			if e.Class == "code" {
				d.BrokenCode = true
			}
			if e.Class == "kernel" {
				d.KernelFault = true
			}
		}
	}
}

func derivePackages(doc *ir.IR) {
	// Package derived: nodes whose file's directory is the package path.
	byDir := map[string][]*ir.Node{}
	for i := range doc.Nodes {
		dir := dirOfSlash(doc.Nodes[i].File)
		byDir[dir] = append(byDir[dir], &doc.Nodes[i])
	}
	for i := range doc.Packages {
		p := &doc.Packages[i]
		ns := byDir[p.Path]
		p.Derived.NodeCount = len(ns)
		if len(ns) > 0 {
			byType := map[string]int{}
			for _, n := range ns {
				byType[n.Type]++
			}
			p.Derived.NodesByType = byType
		}
	}
}

func dirOfSlash(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' {
			if i == 0 {
				return "."
			}
			return p[:i]
		}
	}
	return "."
}

func nodeIDs(doc *ir.IR) []string {
	ids := make([]string, len(doc.Nodes))
	for i, n := range doc.Nodes {
		ids[i] = n.BackboneID
	}
	return ids
}

func adj(edges []ir.Edge) map[string][]string {
	out := map[string][]string{}
	seen := map[string]map[string]bool{}
	for _, e := range edges {
		if seen[e.From] == nil {
			seen[e.From] = map[string]bool{}
		}
		if !seen[e.From][e.To] {
			seen[e.From][e.To] = true
			out[e.From] = append(out[e.From], e.To)
		}
	}
	for k := range out {
		sort.Strings(out[k])
	}
	return out
}

// sccs is Tarjan's algorithm; components are returned in deterministic order.
func sccs(ids []string, graph map[string][]string) [][]string {
	sorted := append([]string(nil), ids...)
	sort.Slice(sorted, func(i, j int) bool { return order.Less(sorted[i], sorted[j]) })
	index := map[string]int{}
	low := map[string]int{}
	onStack := map[string]bool{}
	var stack []string
	var comps [][]string
	counter := 0
	var visit func(v string)
	visit = func(v string) {
		index[v] = counter
		low[v] = counter
		counter++
		stack = append(stack, v)
		onStack[v] = true
		for _, w := range graph[v] {
			if _, ok := index[w]; !ok {
				visit(w)
				if low[w] < low[v] {
					low[v] = low[w]
				}
			} else if onStack[w] {
				if index[w] < low[v] {
					low[v] = index[w]
				}
			}
		}
		if low[v] == index[v] {
			var comp []string
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[w] = false
				comp = append(comp, w)
				if w == v {
					break
				}
			}
			comps = append(comps, comp)
		}
	}
	for _, id := range sorted {
		if _, ok := index[id]; !ok {
			visit(id)
		}
	}
	return comps
}

func longestPaths(cond map[int]map[int]bool) map[int]int {
	depth := map[int]int{}
	var visit func(v int, stack map[int]bool) int
	visit = func(v int, stack map[int]bool) int {
		if dv, ok := depth[v]; ok {
			return dv
		}
		if stack[v] {
			return 0
		}
		stack[v] = true
		best := 0
		for w := range cond[v] {
			if cand := 1 + visit(w, stack); cand > best {
				best = cand
			}
		}
		delete(stack, v)
		depth[v] = best
		return best
	}
	for v := range cond {
		visit(v, map[int]bool{})
	}
	return depth
}

func edgeResolved(e *ir.Edge, nodes map[string]*ir.Node) bool {
	_, ok := nodes[e.To]
	return ok && nodes[e.From] != nil
}
