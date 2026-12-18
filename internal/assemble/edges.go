package assemble

import (
	"sort"
	"strconv"

	"github.com/huseyinonalcom/hoc-backbone/internal/ir"
)

// --- declared edges (§8.4, §8.5) ---

func (a *assembler) edgeWorkFor(from, to, kind string, unresolved bool) *edgeWork {
	if a.edgesByKey == nil {
		a.edgesByKey = map[string]*edgeWork{}
	}
	key := from + "\x00" + to + "\x00" + kind
	if ew, ok := a.edgesByKey[key]; ok {
		return ew
	}
	ew := &edgeWork{from: from, to: to, kind: kind, unresolved: unresolved, sources: map[string]bool{}}
	a.edgesByKey[key] = ew
	a.edges = append(a.edges, ew)
	return ew
}

func (a *assembler) addDeclared(from, to, kind string, loc ir.Location) {
	if from == to {
		return
	}
	_, resolved := a.nodeByID[to]
	ew := a.edgeWorkFor(from, to, kind, !resolved)
	ew.sources["declared"] = true
	ew.locations = append(ew.locations, loc)
}

func (a *assembler) buildDeclaredEdges() {
		for _, nw := range a.nodes {
			if nw.node.Props == nil {
				continue
			}
			a.walkDeclaredProps(nw, nw.node.Props, []any{})
		}
}

// walkDeclaredProps walks a props tree (§8.3): arrays and plain objects
// element by element; every $expr of kind ref or node yields a declared
// contains edge from the node to its ref target. Plain values create
// no edges.
func (a *assembler) walkDeclaredProps(owner *nodeWork, v any, segs []any) {
		switch c := v.(type) {
		case map[string]any:
			if kind, isExpr := c["$expr"].(string); isExpr {
				if kind == "ref" || kind == "node" {
					ref, _ := c["ref"].(string)
					if ref == "" {
						return
					}
					target := ref
					if nid, ok := a.declNodeID[ref]; ok && nid != "" {
						target = nid
					}
					rng := exprRange(c)
					if rng == nil {
						r := owner.node.Range
						rng = &r
					}
					a.addDeclared(owner.node.BackboneID, target, "contains", ir.Location{File: owner.file, Range: *rng, Via: "declared"})
				}
				return
			}
			keys := make([]string, 0, len(c))
			for k := range c {
				keys = append(keys, k)
			}
			sort.Slice(keys, func(i, j int) bool { return ir.StringLess(keys[i], keys[j]) })
			for _, k := range keys {
				a.walkDeclaredProps(owner, c[k], appendSegCopy(segs, k))
			}
		case []any:
			for i, el := range c {
				a.walkDeclaredProps(owner, el, appendSegCopy(segs, i))
			}
		}
}

// declaredValueRanges collects the ranges of $expr ref/node values in a
// props tree whose target is a node: the declared contains edge already
// records that relation, so occurrences there are not observed calls
// (§10.4). A ref to a declaration that is not a node (a named handler
// function) stays observable, so calls made through it are followed.
func (a *assembler) declaredValueRanges(nw *nodeWork, v any, segs []any) []ir.Range {
	var out []ir.Range
	switch c := v.(type) {
	case map[string]any:
		if kind, isExpr := c["$expr"].(string); isExpr {
			if (kind == "ref" || kind == "node") && a.refIsNode(c) {
				if rng := exprRange(c); rng != nil {
					out = append(out, *rng)
				}
				if rng := rangeAtSegsOf(nw, segs); rng != nil {
					out = append(out, *rng)
				}
			}
			return out
		}
		for k, val := range c {
			out = append(out, a.declaredValueRanges(nw, val, appendSegCopy(segs, k))...)
		}
	case []any:
		for i, el := range c {
			out = append(out, a.declaredValueRanges(nw, el, appendSegCopy(segs, i))...)
		}
	}
	return out
}

// refIsNode reports whether a ref/node $expr targets a node.
func (a *assembler) refIsNode(expr map[string]any) bool {
	ref, _ := expr["ref"].(string)
	if ref == "" {
		return false
	}
	if nid, ok := a.declNodeID[ref]; ok && nid != "" {
		ref = nid
	}
	_, isNode := a.nodeByID[ref]
	return isNode
}
// --- observed edges (§10.4) ---

type occ struct {
	file       string
	fromDeclID string
	fromNested []any
	toDeclID   string
	rng        ir.Range
	via        string
	chain      int
	index      int

	sourceNode string
	targetNode string
	eligible   bool
	helper     bool
	contHelper string // containing helper decl id ("" if none)
}

func (a *assembler) buildObservedEdges() {
	if len(a.in.Records) == 0 {
		return
	}
	// Declaration indexes.
	declByFileName := map[string]map[string]string{}
	declPrim := map[string]string{}
	declMemberContainer := map[string]string{}
	for p, fw := range a.files {
		byName := map[string]string{}
		for _, dw := range fw.decls {
			byName[dw.decl.Name] = dw.decl.ID
			declPrim[dw.decl.ID] = dw.decl.Primitive
			if dw.decl.Member {
				declMemberContainer[dw.decl.ID] = dw.decl.Container
			}
		}
		declByFileName[p] = byName
	}
	helperSet := map[string]bool{}
	for id, prim := range declPrim {
		if prim != "function" && prim != "method" && prim != "class" {
			continue
		}
		if _, isNode := a.declNodeID[id]; isNode {
			continue
		}
		// Contained (R7) in a declaration that is part of a node?
		if cont, isMember := declMemberContainer[id]; isMember {
			// Find container decl in the same file as id.
			if cid := declIDByNameInFileOf(a, id, cont); cid != "" {
				if _, inNode := a.declNodeID[cid]; inNode {
					continue
				}
			}
		}
		helperSet[id] = true
	}
	containingHelper := func(declID string) string {
		if helperSet[declID] {
			return declID
		}
		if cont, isMember := declMemberContainer[declID]; isMember {
			if cid := declIDByNameInFileOf(a, declID, cont); cid != "" && helperSet[cid] {
				return cid
			}
		}
		return ""
	}

		// Consumed props ranges per node (§10.4 exclusions): the ranges of
		// $expr ref/node values, which declared edges already account for.
		consumed := map[string][]ir.Range{}
		for _, nw := range a.nodes {
			if nw.node.Props == nil {
				continue
			}
			if ranges := a.declaredValueRanges(nw, nw.node.Props, []any{}); len(ranges) > 0 {
				consumed[nw.node.BackboneID] = ranges
			}
		}
	var occs []occ
	for _, rec := range a.recFiles {
		byName := declByFileName[rec.Path]
		if byName == nil {
			continue
		}
		for _, r := range rec.References {
			fromID := byName[r.From]
			if fromID == "" {
				continue
			}
			o := occ{
				file:       rec.Path,
				fromDeclID: fromID,
				toDeclID:   r.To,
				rng:        r.Range,
				via:        r.Via,
				chain:      r.Chain,
				index:      r.Index,
			}
			if nested, ok := r.FromNested.([]any); ok {
				o.fromNested = nested
			}
			// Source attribution (§10.3).
			o.sourceNode = a.sourceNodeOf(o, byName, declMemberContainer)
			o.contHelper = containingHelper(fromID)
			// Consumed-props exclusion.
			if o.sourceNode != "" {
				excluded := false
				for _, cr := range consumed[o.sourceNode] {
					if rangeWithin(o.rng, cr) {
						excluded = true
						break
					}
				}
				if excluded {
					continue
				}
			}
			// Eligibility and helper classification. A member of a
			// node container targets the container's node (§10.3
			// representation, §10.4 filter).
			targetID := a.declNodeID[o.toDeclID]
			if targetID == "" {
				if cont, isMember := declMemberContainer[o.toDeclID]; isMember {
					if cid := declIDByNameInFileOf(a, o.toDeclID, cont); cid != "" {
						targetID = a.declNodeID[cid]
					}
				}
			}
			if targetID != "" {
				o.targetNode = targetID
				if tw := a.nodeByID[targetID]; tw != nil && a.ctorBased[tw] {
					o.eligible = true
				} else if p := declPrim[o.toDeclID]; p == "function" || p == "method" || p == "class" {
					o.eligible = true
				}
			}
			o.helper = helperSet[o.toDeclID]
			occs = append(occs, o)
		}
	}

	// Chain grouping.
	chains := map[string][]occ{}
	var chainKeys []string
	for _, o := range occs {
		k := o.file + "\x00" + intKey(o.chain)
		if _, seen := chains[k]; !seen {
			chainKeys = append(chainKeys, k)
		}
		chains[k] = append(chains[k], o)
	}
	sort.Strings(chainKeys)
	type contrib struct {
		from, to string
		loc      ir.Location
	}
	var contribs []contrib
	// Body occurrences per helper (source-less).
	bodyByHelper := map[string][]occ{}
	for _, o := range occs {
		if o.sourceNode == "" && o.contHelper != "" {
			bodyByHelper[o.contHelper] = append(bodyByHelper[o.contHelper], o)
		}
	}
	for _, k := range chainKeys {
		group := chains[k]
		sort.SliceStable(group, func(i, j int) bool { return group[i].index < group[j].index })
		maxEligible := -1
		maxHelper := -1
		for _, o := range group {
			if o.eligible && o.index > maxEligible {
				maxEligible = o.index
			}
			if o.helper && o.index > maxHelper {
				maxHelper = o.index
			}
		}
		for _, o := range group {
			if o.sourceNode != "" && o.eligible && o.index == maxEligible && o.sourceNode != o.targetNode {
				contribs = append(contribs, contrib{from: o.sourceNode, to: o.targetNode, loc: ir.Location{File: o.file, Range: o.rng, Via: o.via}})
				continue
			}
			// Followed occurrence?
			if o.eligible || !o.helper {
				continue
			}
			if maxEligible >= 0 || o.index != maxHelper {
				continue
			}
			if o.sourceNode == "" && o.contHelper == "" {
				continue
			}
			if o.sourceNode == "" {
				continue // body occurrences are only followed as BFS steps
			}
			for _, res := range a.bfsIndirect(o, bodyByHelper) {
				if res.to == o.sourceNode {
					continue
				}
				contribs = append(contribs, contrib{from: o.sourceNode, to: res.to, loc: res.loc})
			}
		}
	}
		for _, c := range contribs {
			ew := a.edgeWorkFor(c.from, c.to, "call", false)
			ew.sources["observed"] = true
			ew.locations = append(ew.locations, c.loc)
		}
}
type indirectResult struct {
	to  string
	loc ir.Location
}

type hopWork struct {
	decl   string
	file   string
	range_ ir.Range
}

// bfsIndirect follows one followed occurrence into helper bodies and
// returns one result per reachable target node (§10.4): each at its
// shortest helper sequence, ties broken by the through comparison.
func (a *assembler) bfsIndirect(start occ, bodyByHelper map[string][]occ) map[string]indirectResult {
	type item struct {
		helper  string
		through []hopWork
		visited map[string]bool
	}
	expand := func(it item) (terminals []indirectResult, nexts []item) {
		body := bodyByHelper[it.helper]
		// Group body occs by chain.
		groups := map[string][]occ{}
		var keys []string
		for _, o := range body {
			k := o.file + "\x00" + intKey(o.chain)
			if _, seen := groups[k]; !seen {
				keys = append(keys, k)
			}
			groups[k] = append(groups[k], o)
		}
		sort.Strings(keys)
		for _, k := range keys {
			group := groups[k]
			sort.SliceStable(group, func(i, j int) bool { return group[i].index < group[j].index })
			maxEligible, maxHelper := -1, -1
			var termOcc *occ
			var helperOcc *occ
			for i := range group {
				o := &group[i]
				if o.eligible && o.index > maxEligible {
					maxEligible = o.index
					termOcc = o
				}
				if o.helper && o.index > maxHelper {
					maxHelper = o.index
					helperOcc = o
				}
			}
			if termOcc != nil {
				through := append(append([]hopWork(nil), it.through...), hopWork{decl: it.helper, file: termOcc.file, range_: termOcc.rng})
				terminals = append(terminals, indirectResult{to: termOcc.targetNode, loc: ir.Location{
					File: start.file, Range: start.rng, Via: start.via, Through: hopsToIR(through),
				}})
				continue
			}
			if helperOcc != nil && !it.visited[helperOcc.toDeclID] {
				visited := map[string]bool{}
				for v := range it.visited {
					visited[v] = true
				}
				visited[helperOcc.toDeclID] = true
				through := append(append([]hopWork(nil), it.through...), hopWork{decl: it.helper, file: helperOcc.file, range_: helperOcc.rng})
				nexts = append(nexts, item{helper: helperOcc.toDeclID, through: through, visited: visited})
			}
		}
		return terminals, nexts
	}
	visited0 := map[string]bool{start.toDeclID: true}
	level := []item{{helper: start.toDeclID, visited: visited0}}
	found := map[string]indirectResult{}
	for len(level) > 0 {
		var allTerminals []indirectResult
		var nextLevel []item
		for _, it := range level {
			terms, nexts := expand(it)
			allTerminals = append(allTerminals, terms...)
			nextLevel = append(nextLevel, nexts...)
		}
		// First level reaching a target is its shortest sequence;
		// within the level keep the through-first result per target.
		byTarget := map[string]indirectResult{}
		for _, t := range allTerminals {
			if cur, seen := byTarget[t.to]; !seen || a.throughLess(t.loc.Through, cur.loc.Through) {
				byTarget[t.to] = t
			}
		}
		for to, t := range byTarget {
			if _, seen := found[to]; !seen {
				found[to] = t
			}
		}
		level = nextLevel
	}
	return found
}

func hopsToIR(hops []hopWork) []ir.Hop {
	out := make([]ir.Hop, len(hops))
	for i, h := range hops {
		out[i] = ir.Hop{Declaration: h.decl, Range: h.range_}
	}
	return out
}

// throughLess compares hop sequences by (file, range.start) per hop, then
// the shorter sequence first (§10.4). A hop's file is its declaration's file.
func (a *assembler) throughLess(x, y []ir.Hop) bool {
	for i := 0; i < len(x) && i < len(y); i++ {
		fx, fy := a.declFileOf(x[i].Declaration), a.declFileOf(y[i].Declaration)
		if fx != fy {
			return ir.StringLess(fx, fy)
		}
		if x[i].Range.Start != y[i].Range.Start {
			return rangeStartLess(x[i].Range.Start, y[i].Range.Start)
		}
	}
	return len(x) < len(y)
}

func (a *assembler) declFileOf(declID string) string {
	for p, fw := range a.files {
		for _, dw := range fw.decls {
			if dw.decl.ID == declID {
				return p
			}
		}
	}
	return ""
}

func intKey(n int) string { return strconv.Itoa(n) }

func (a *assembler) sourceNodeOf(o occ, byName map[string]string, memberContainer map[string]string) string {
	nodeID := a.declNodeID[o.fromDeclID]
	if nodeID == "" {
		// §10.3: a member of a node container belongs to the
		// container's node.
		if cont, isMember := memberContainer[o.fromDeclID]; isMember {
			if cid := byName[cont]; cid != "" {
				nodeID = a.declNodeID[cid]
			}
		}
	}
	if len(o.fromNested) == 0 {
		return nodeID
	}
	if nodeID == "" {
		return ""
	}
	start := a.nodeByID[nodeID]
	if start == nil {
		return ""
	}
	// §10.3: the source is the innermost nested node whose props
	// contain the occurrence. nodeAtPath descends plain objects and
	// arrays and crosses node boundaries; a path that stops early
	// still belongs to the enclosing node reached so far.
	cur, _ := a.nodeAtPath(start, o.fromNested)
	return cur.node.BackboneID
}

func declIDByNameInFileOf(a *assembler, declID, name string) string {
	// Find the file containing declID, then the decl named name there.
	for _, fw := range a.files {
		for _, dw := range fw.decls {
			if dw.decl.ID == declID {
				for _, other := range fw.decls {
					if other.decl.Name == name {
						return other.decl.ID
					}
				}
				return ""
			}
		}
	}
	return ""
}

func collectValueRanges(nw *nodeWork, v any, segs []any) []ir.Range {
	var out []ir.Range
	if rng := rangeAtSegsOf(nw, segs); rng != nil {
		out = append(out, *rng)
	}
	switch c := v.(type) {
	case map[string]any:
		if rng := exprRange(c); rng != nil {
			out = append(out, *rng)
		}
		for k, val := range c {
			out = append(out, collectValueRanges(nw, val, appendSegCopy(segs, k))...)
		}
	case []any:
		for i, el := range c {
			out = append(out, collectValueRanges(nw, el, appendSegCopy(segs, i))...)
		}
	}
	return out
}

func rangeAtSegsOf(nw *nodeWork, segs []any) *ir.Range {
	for _, r := range nw.propRanges {
		if segsEqual(r.Path, segs) {
			rng := r.Range
			return &rng
		}
	}
	return nil
}

func rangeWithin(r, outer ir.Range) bool {
	afterOrEqual := func(p, q ir.Pos) bool {
		return p[0] > q[0] || (p[0] == q[0] && p[1] >= q[1])
	}
	beforeOrEqual := func(p, q ir.Pos) bool {
		return p[0] < q[0] || (p[0] == q[0] && p[1] <= q[1])
	}
	return afterOrEqual(r.Start, outer.Start) && beforeOrEqual(r.End, outer.End)
}

// finalizeNodes sorts and dedupes edge locations (§10.5).
func (a *assembler) finalizeNodes() {
	for _, ew := range a.edges {
		ew.locations = sortLocations(ew.locations)
	}
}

func sortLocations(locs []ir.Location) []ir.Location {
	sort.SliceStable(locs, func(i, j int) bool {
		a, b := locs[i], locs[j]
		if a.File != b.File {
			return ir.StringLess(a.File, b.File)
		}
		if a.Range.Start != b.Range.Start {
			return rangeStartLess(a.Range.Start, b.Range.Start)
		}
		if a.Range.End != b.Range.End {
			return rangeStartLess(a.Range.End, b.Range.End)
		}
		return a.Via < b.Via
	})
	// Dedupe exact (file, range, via, through).
	out := locs[:0]
	for i, l := range locs {
		if i > 0 {
			prev := locs[i-1]
			if prev.File == l.File && prev.Range == l.Range && prev.Via == l.Via && hopsEqual(prev.Through, l.Through) {
				continue
			}
		}
		out = append(out, l)
	}
	return out
}

func hopsEqual(a, b []ir.Hop) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Declaration != b[i].Declaration || a[i].Range != b[i].Range {
			return false
		}
	}
	return true
}
