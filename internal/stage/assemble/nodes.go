package assemble

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/protocol/esc"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/declmatch"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/getpath"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/selector"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/selindex"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/warning"
	"github.com/huseyinonalcom/hoc-backbone/protocol"
)

type nestedExprPatch struct {
	expr map[string]any
	node *nodeWork
}

func (a *assembler) buildNodes() {
	// Iterate files in path order for deterministic creation order.
	var paths []string
	for p := range a.files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		fw := a.files[p]
		// fw.decls contains declWork pointers aligned with entry.Declarations.
		for _, dw := range fw.decls {
			rec := dw.record
			if rec == nil || rec.Tracked == nil {
				continue
			}
			nodeType, ok := a.trackedFor(rec.Tracked.List, rec.Tracked.Index)
			if !ok {
				continue
			}
			nw := &nodeWork{
				constructor: true,
				declID:      dw.decl.ID,
				sortName:    dw.decl.Name,
				file:        p,
			}
			// Structural backbone-id: a top-level node's id is
			// its declaration id.
			nw.node = &ir.Node{
				BackboneID: dw.decl.ID,
				Type:       nodeType,
				File:       p,
				Range:      dw.decl.Range,
			}
			a.nodes = append(a.nodes, nw)
			a.nodesByDeclID[dw.decl.ID] = nw
			a.ctorBased[nw] = true
			nw.propRanges = propRangesOf(rec)
			tc := &transformCtx{a: a, owner: nw, segs: []any{}, ranges: nw.propRanges, file: p}
			nw.node.Props = tc.transform(rec.Props)
		}
	}
	// Primitive nodes: languagePrimitive leaves, first by name wins.
	a.buildPrimitiveNodes(paths)
	// Patch nested $expr refs to structural backbone-ids.
	for _, patch := range a.nestedPatches {
		patch.expr["ref"] = patch.node.node.BackboneID
	}
	for _, nw := range a.nodes {
		a.nodeByID[nw.node.BackboneID] = nw
	}
	// Declaration -> node mapping (tracked, primitive, R5 bound).
	a.mapDeclarations()
	// A $expr ref to a declaration that is part of a
	// node reads as that node's backbone-id in the IR (nested-node
	// refs were already patched above; this covers ref/call kinds
	// pointing at R5-bound or primitive declarations).
	for _, nw := range a.nodes {
		remapExprRefs(nw.node.Props, a.declNodeID)
	}
}

func remapExprRefs(v any, declNodeID map[string]string) {
	switch c := v.(type) {
	case map[string]any:
		if _, isExpr := c["$expr"].(string); isExpr {
			if ref, ok := c["ref"].(string); ok {
				if nid, ok := declNodeID[ref]; ok {
					c["ref"] = nid
				}
			}
			return
		}
		for _, val := range c {
			remapExprRefs(val, declNodeID)
		}
	case []any:
		for _, el := range c {
			remapExprRefs(el, declNodeID)
		}
	}
}

// copyDynamicValue deep-copies a $dynamic payload, demoting any
// node-kind $expr to a plain call.
func copyDynamicValue(v any) any {
	switch c := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(c))
		for k, val := range c {
			if k == "constructor" || k == "props" {
				continue
			}
			if k == "$expr" {
				if s, ok := val.(string); ok && s == "node" {
					out[k] = "call"
					continue
				}
			}
			out[k] = copyDynamicValue(val)
		}
		return out
	case []any:
		out := make([]any, len(c))
		for i, el := range c {
			out[i] = copyDynamicValue(el)
		}
		return out
	default:
		return v
	}
}

// propRange mirrors the adapter's prop-range payload shape.
type propRange struct {
	Path  []any
	Range ir.Range
}

func propRangesOf(rec *protocol.AdapterDecl) []propRange {
	if rec.PropRanges == nil {
		return nil
	}
	if rs, ok := rec.PropRanges.([]propRange); ok {
		return rs
	}
	return nil
}

type transformCtx struct {
	a      *assembler
	owner  *nodeWork
	segs   []any
	ranges []propRange
	file   string
}

func (tc *transformCtx) transform(v any) any {
	switch c := v.(type) {
	case map[string]any:
		if kind, isExpr := c["$expr"].(string); isExpr && kind == "node" {
			return tc.transformNested(c)
		}
		out := make(map[string]any, len(c))
		for k, val := range c {
			if k == "$dynamic" {
				// $dynamic entries are stored in props (not
				// addressable). constructor calls inside
				// $dynamic are not nodes, so node-kind entries lose
				// their adapter constructor/props payload and read
				// as plain calls.
				out[k] = copyDynamicValue(val)
				continue
			}
			sub := *tc
			sub.segs = appendSegCopy(tc.segs, k)
			out[k] = sub.transform(val)
		}
		return out
	case []any:
		out := make([]any, len(c))
		for i, el := range c {
			sub := *tc
			sub.segs = appendSegCopy(tc.segs, i)
			out[i] = sub.transform(el)
		}
		return out
	default:
		return v
	}
}

func (tc *transformCtx) transformNested(c map[string]any) any {
	a := tc.a
	list, index := ctorRefOf(c)
	nodeType, ok := a.trackedFor(list, index)
	if !ok {
		// An unresolvable constructor index creates no node;
		// the adapter-only constructor/props fields never leak
		// into the IR.
		out := make(map[string]any, len(c))
		for k, v := range c {
			if k != "constructor" && k != "props" {
				out[k] = v
			}
		}
		return out
	}
	rangesRel := stripPrefix(tc.ranges, tc.segs)
	nw := &nodeWork{
		constructor: true,
		file:        tc.file,
		parent:      tc.owner,
		parentSegs:  append([]any(nil), tc.segs...),
		propRanges:  rangesRel,
		sortName:    pathString(tc.segs),
	}
	// Structural backbone-id: container backbone-id plus "~"
	// plus the props path. The parent was created first, so its id is set.
	nw.node = &ir.Node{
		BackboneID: tc.owner.node.BackboneID + "~" + pathString(tc.segs),
		Type:       nodeType,
		File:       tc.file,
	}
	if rng := exprRange(c); rng != nil {
		nw.node.Range = *rng
	}
	a.nodes = append(a.nodes, nw)
	a.ctorBased[nw] = true
	sub := &transformCtx{a: a, owner: nw, segs: []any{}, ranges: rangesRel, file: tc.file}
	if propsRaw, present := c["props"]; present {
		nw.node.Props = sub.transform(propsRaw)
	}
	out := map[string]any{"$expr": "node"}
	for _, k := range []string{"range", "text", "truncated"} {
		if val, present := c[k]; present {
			out[k] = val
		}
	}
	a.nestedPatches = append(a.nestedPatches, nestedExprPatch{expr: out, node: nw})
	return out
}

func ctorRefOf(c map[string]any) (string, int) {
	ref, ok := c["constructor"].(map[string]any)
	if !ok {
		return "", -1
	}
	list, _ := ref["list"].(string)
	switch idx := ref["index"].(type) {
	case int:
		return list, idx
	case float64:
		return list, int(idx)
	}
	return list, -1
}

func exprRange(v any) *ir.Range {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	switch rng := m["range"].(type) {
	case ir.Range:
		r := rng
		return &r
	case *ir.Range:
		if rng != nil {
			r := *rng
			return &r
		}
	case map[string]any:
		start, okStart := posOf(rng["start"])
		end, okEnd := posOf(rng["end"])
		if okStart && okEnd {
			return &ir.Range{Start: start, End: end}
		}
	}
	return nil
}

// posOf reads a decoded JSON position ([line, col]).
func posOf(v any) (ir.Pos, bool) {
	arr, isArr := v.([]any)
	if !isArr || len(arr) != 2 {
		return ir.Pos{}, false
	}
	var p ir.Pos
	for i, el := range arr {
		switch n := el.(type) {
		case float64:
			p[i] = int(n)
		case int:
			p[i] = n
		case json.Number:
			x, err := n.Int64()
			if err != nil {
				return ir.Pos{}, false
			}
			p[i] = int(x)
		default:
			return ir.Pos{}, false
		}
	}
	return p, true
}

func appendSegCopy(segs []any, seg any) []any {
	out := make([]any, len(segs)+1)
	copy(out, segs)
	out[len(segs)] = seg
	return out
}

func stripPrefix(ranges []propRange, prefix []any) []propRange {
	if len(prefix) == 0 {
		return ranges
	}
	var out []propRange
	for _, r := range ranges {
		if len(r.Path) < len(prefix) {
			continue
		}
		match := true
		for i, seg := range prefix {
			if !segEqual(r.Path[i], seg) {
				match = false
				break
			}
		}
		if match {
			out = append(out, propRange{Path: append([]any(nil), r.Path[len(prefix):]...), Range: r.Range})
		}
	}
	return out
}

func segsEqual(a, b []any) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !segEqual(a[i], b[i]) {
			return false
		}
	}
	return true
}

func segEqual(a, b any) bool {
	switch av := a.(type) {
	case string:
		bv, ok := b.(string)
		return ok && av == bv
	case int:
		switch bv := b.(type) {
		case int:
			return av == bv
		case float64:
			return float64(av) == bv
		}
	}
	return false
}

func pathString(segs []any) string {
	parts := make([]string, len(segs))
	for i, seg := range segs {
		switch s := seg.(type) {
		case string:
			parts[i] = esc.Esc(s, protocol.ReservedNestedKey)
		case int:
			parts[i] = strconv.Itoa(s)
		case float64:
			parts[i] = strconv.Itoa(int(s))
		default:
			parts[i] = fmt.Sprint(s)
		}
	}
	return strings.Join(parts, ".")
}

func (a *assembler) buildPrimitiveNodes(paths []string) {
	// Types whose leaf value is a languagePrimitives.	 term, in name order.
	var typeNames []string
	for name, leaf := range a.nodeTypes {
		if strings.HasPrefix(leaf.Type, "languagePrimitives.") {
			typeNames = append(typeNames, name)
		}
	}
	sort.Strings(typeNames)
	if len(typeNames) == 0 {
		return
	}
	opts := selector.Options{}
	for _, name := range typeNames {
		cs, err := selector.Compile(a.nodeTypes[name].Type, selector.CtxNodeTypeSelect, opts)
		if err != nil {
			continue
		}
		a.selectors[name] = []selector.Selector{cs}
	}
	empty := selindex.Build(&ir.IR{Files: []ir.FileEntry{}, Nodes: []ir.Node{}, Edges: []ir.Edge{}})
	overlapWarned := map[string]bool{}
	claimed := map[string]string{}
	for _, p := range paths {
		fw := a.files[p]
		for _, dw := range fw.decls {
			if dw.record != nil && dw.record.Primitive == "node" {
				continue // tracked decls and R5 impls already handled
			}
			if _, already := a.nodesByDeclID[dw.decl.ID]; already {
				continue
			}
			dv := selector.DeclView{Decl: dw.decl, File: p, Language: dw.lang}
			var matched []string
			for _, name := range typeNames {
				for _, sel := range a.selectors[name] {
					if declmatch.Match(empty, sel, dv, "") {
						matched = append(matched, name)
						break
					}
				}
			}
			if len(matched) == 0 {
				continue
			}
			for i := 0; i < len(matched); i++ {
				for j := i + 1; j < len(matched); j++ {
					pair := matched[i] + "|" + matched[j]
					if !overlapWarned[pair] {
						overlapWarned[pair] = true
						a.warnings = append(a.warnings, warning.Warning{
							ID:      "backbone/config/node-type-overlap",
							Key:     pair,
							Message: fmt.Sprintf("node types %s and %s both claim declarations (for example %s)", matched[i], matched[j], dw.decl.ID),
							Detail:  pair,
						})
					}
				}
			}
			winner := matched[0]
			if _, taken := claimed[dw.decl.ID]; taken {
				continue
			}
			claimed[dw.decl.ID] = winner
			nw := &nodeWork{
				constructor: false,
				declID:      dw.decl.ID,
				sortName:    dw.decl.Name,
				file:        p,
			}
			// Primitive node backbone-id is the declaration id.
			nw.node = &ir.Node{
				BackboneID: dw.decl.ID,
				Type:       winner,
				File:       p,
				Range:      dw.decl.Range,
			}
			a.nodes = append(a.nodes, nw)
			a.primitiveByDecl[dw.decl.ID] = nw
		}
	}
}
func (a *assembler) mapDeclarations() {
	// Constructor top-level decls.
	for declID, nw := range a.nodesByDeclID {
		a.declNodeID[declID] = nw.node.BackboneID
	}
	// Primitive decls.
	for declID, nw := range a.primitiveByDecl {
		a.declNodeID[declID] = nw.node.BackboneID
	}
	// R5 bound implementations.
	for _, p := range sortedFilePaths(a.files) {
		fw := a.files[p]
		for _, dw := range fw.decls {
			if dw.record == nil || dw.record.BoundTo == "" {
				continue
			}
			owner, ok := a.nodesByDeclID[dw.record.BoundTo]
			if !ok {
				continue
			}
			target := owner
			if nested, ok := dw.record.BoundToNested.([]any); ok && len(nested) > 0 {
				cur, valid := a.nodeAtPath(owner, nested)
				if !valid {
					continue
				}
				target = cur
			}
			a.declNodeID[dw.decl.ID] = target.node.BackboneID
		}
	}
}

// nodeAtPath resolves an absolute props path starting at
// start's node: it descends plain objects and arrays within the
// current node's props and crosses into a nested node whenever the
// value at a segment is a node $expr. The result is the
// innermost node reached; ok is false when a segment does not
// resolve in the current props tree.
func (a *assembler) nodeAtPath(start *nodeWork, segs []any) (*nodeWork, bool) {
	cur := start
	rest := segs
	for len(rest) > 0 {
		v := cur.node.Props
		crossed := false
		for i := 0; i < len(rest); i++ {
			next, ok := getpath.Get(v, []any{rest[i]})
			if !ok {
				return cur, false
			}
			v = next
			if ref, isNode := nodeExprRef(v); isNode {
				nw := a.nodeByID[ref]
				if nw == nil {
					if nid, isDecl := a.declNodeID[ref]; isDecl {
						nw = a.nodeByID[nid]
					}
				}
				if nw == nil {
					return cur, false
				}
				cur = nw
				rest = rest[i+1:]
				crossed = true
				break
			}
		}
		if !crossed {
			break
		}
	}
	return cur, true
}

// nodeExprRef reports whether v is a node-kind $expr and returns
// its ref.
func nodeExprRef(v any) (string, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return "", false
	}
	kind, _ := m["$expr"].(string)
	if kind != "node" {
		return "", false
	}
	ref, _ := m["ref"].(string)
	if ref == "" {
		return "", false
	}
	return ref, true
}

func sortedFilePaths(files map[string]*fileWork) []string {
	out := make([]string, 0, len(files))
	for p := range files {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}
