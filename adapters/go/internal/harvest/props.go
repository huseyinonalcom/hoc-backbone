package harvest

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/protocol"
	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/protocol/extref"
)

// PropRange is one adapter propRanges entry: a props path (stored
// keys and array indices) and the range of the producing expression.
type PropRange struct {
	Path  []any          `json:"path"`
	Range protocol.Range `json:"range"`
}

// finishFile is harvest phase 2: props extraction, reference collection,
// and R5 binding for one file.
func (h *harvester) finishFile(fs *fileState) protocol.HarvestRecord {
	if fs.unreadable != nil {
		h.loadDiags = append(h.loadDiags, Diagnostic{
			ID: "backbone/harvest/unreadable", File: fs.input.Rel, Syntax: true, Detail: fs.unreadable.Error(),
		})
		return protocol.HarvestRecord{Record: "file", Path: fs.input.Rel, ContentHash: "unreadable"}
	}
	for _, w := range fs.decls {
		if w.trackedIdx >= 0 {
			fs.extractRootProps(w)
		}
	}
	fs.collectRefs()
	normalizeRefs(fs.refs)
	// R5: bind named implementations referenced exactly once, in props.
	for funcID, cand := range fs.boundCandidates {
		if fs.refCounts[funcID] != 1 {
			continue
		}
		work := fs.declByID(funcID)
		if work == nil {
			continue
		}
		work.rec.BoundTo = cand.ownerID
		if len(cand.nested) > 0 {
			work.rec.BoundToNested = append([]any(nil), cand.nested...)
		}
		work.rec.Primitive = "node"
	}
	decls := make([]protocol.AdapterDecl, 0, len(fs.decls))
	for _, w := range fs.decls {
		decls = append(decls, w.rec)
	}
	sort.SliceStable(decls, func(i, j int) bool {
		if decls[i].Range.Start != decls[j].Range.Start {
			return rangeStartLess(decls[i].Range.Start, decls[j].Range.Start)
		}
		return decls[i].Name < decls[j].Name
	})
	return protocol.HarvestRecord{
		Record:       "file",
		Path:         fs.input.Rel,
		ContentHash:  contentHashOf(fs.content),
		Generated:    isGenerated(fs.content),
		Declarations: decls,
		References:   fs.refs,
	}
}

// normalizeRefs renumbers chains 0-based dense in order of each
// chain's first occurrence and sorts references by
// range.start. The walker allocates 1-based ids with gaps (spines
// that record nothing); grouping in the kernel is by equality, but
// the wire form must be dense.
func normalizeRefs(refs []protocol.AdapterReference) {
	if len(refs) == 0 {
		return
	}
	first := map[int]protocol.Pos{}
	var olds []int
	for _, r := range refs {
		if _, ok := first[r.Chain]; !ok {
			first[r.Chain] = r.Range.Start
			olds = append(olds, r.Chain)
		} else if rangeStartLess(r.Range.Start, first[r.Chain]) {
			first[r.Chain] = r.Range.Start
		}
	}
	sort.Slice(olds, func(i, j int) bool {
		if first[olds[i]] != first[olds[j]] {
			return rangeStartLess(first[olds[i]], first[olds[j]])
		}
		return olds[i] < olds[j]
	})
	remap := map[int]int{}
	for i, old := range olds {
		remap[old] = i
	}
	for i := range refs {
		refs[i].Chain = remap[refs[i].Chain]
	}
	sort.SliceStable(refs, func(i, j int) bool {
		if refs[i].Range.Start != refs[j].Range.Start {
			return rangeStartLess(refs[i].Range.Start, refs[j].Range.Start)
		}
		if refs[i].Chain != refs[j].Chain {
			return refs[i].Chain < refs[j].Chain
		}
		return refs[i].Index < refs[j].Index
	})
}

func rangeStartLess(a, b protocol.Pos) bool {
	return a[0] < b[0] || (a[0] == b[0] && a[1] < b[1])
}

func (fs *fileState) declByID(id string) *declWork {
	for _, w := range fs.decls {
		if w.id == id {
			return w
		}
	}
	return nil
}

// extractRootProps extracts props for one tracked declaration.
func (fs *fileState) extractRootProps(w *declWork) {
	ex := &extractor{fs: fs, owner: w}
	var (
		value     any
		haveValue bool
		ranges    []PropRange
	)
	if w.trackedIdx >= 0 {
		pa := w.propsArg
		entry := &constructorEntry{nodeType: fs.h.st.TrackedTypes[w.trackedIdx].NodeType, propsArg: &pa}
		v, r, ok := ex.rootConstructorValueInner(w.valueExpr, entry)
		value, ranges, haveValue = v, r, ok
	}
	if haveValue {
		w.rec.Props = value
		sortPropRanges(ranges)
		if len(ranges) > 0 {
			w.rec.PropRanges = ranges
		}
	}
}

type constructorEntry struct {
	nodeType string
	propsArg *int
}

func sortPropRanges(rs []PropRange) {
	sort.SliceStable(rs, func(i, j int) bool {
		return pathKey(rs[i].Path) < pathKey(rs[j].Path)
	})
}

func pathKey(path []any) string {
	var b strings.Builder
	for _, seg := range path {
		switch s := seg.(type) {
		case string:
			b.WriteString("s:" + s + "\x00")
		case int:
			b.WriteString("i:" + strconv.Itoa(s) + "\x00")
		default:
			b.WriteString("?:\x00")
		}
	}
	return b.String()
}

// rootConstructorValueInner extracts the props of a top-level constructor
// expression without wrapping it in a node $expr.
func (ex *extractor) rootConstructorValueInner(expr ast.Expr, entry *constructorEntry) (any, []PropRange, bool) {
	e := unwrapValue(expr)
	switch c := e.(type) {
	case *ast.CallExpr:
		idx := 0
		if entry.propsArg != nil {
			idx = *entry.propsArg
		}
		if idx < 0 || idx >= len(c.Args) {
			return nil, nil, false
		}
		v, r := ex.extract(c.Args[idx], []any{}, nil)
		return v, r, true
	case *ast.CompositeLit:
		v, r := ex.compositeValueImpl(c, []any{}, nil)
		return v, r, true
	}
	return nil, nil, false
}

type extractor struct {
	fs    *fileState
	owner *declWork
}

// extract evaluates extraction X for expr at props path segs.
// nested is the props path of the innermost enclosing nested constructor
// call (nil at the top node). Returns the plain-or-$expr value and the
// prop ranges for plain values at or below segs (root excluded when
// segs is empty).
func (ex *extractor) extract(expr ast.Expr, segs []any, nested []any) (any, []PropRange) {
	fs := ex.fs
	e := unwrapValue(expr)
	var ranges []PropRange
	mkExpr := func(kind string, ref string) map[string]any {
		text, truncated := fs.textOf(e)
		m := map[string]any{
			"$expr": kind,
			"range": fs.rangeOf(e.Pos(), e.End()),
			"text":  text,
		}
		if truncated {
			m["truncated"] = true
		}
		if ref != "" {
			m["ref"] = ref
		}
		return m
	}
	recordRange := func() {
		if len(segs) > 0 {
			ranges = append(ranges, PropRange{Path: append([]any(nil), segs...), Range: fs.rangeOf(e.Pos(), e.End())})
		}
	}

	switch c := e.(type) {
	case *ast.BasicLit:
		switch v, state := basicLitValue(c); state {
		case litPlain:
			recordRange()
			return v, ranges
		case litBig:
			return mkExpr("bigint", ""), ranges
		}
		return mkExpr("other", ""), ranges
	case *ast.UnaryExpr:
		// Unary minus on a numeric literal is a plain number.
		if c.Op == token.SUB {
			if v, state := negatedBasicLit(c.X); state == litPlain {
				recordRange()
				return v, ranges
			} else if state == litBig {
				return mkExpr("bigint", ""), ranges
			}
		}
		return mkExpr("other", ""), ranges
	case *ast.Ident:
		switch c.Name {
		case "true":
			recordRange()
			return true, ranges
		case "false":
			recordRange()
			return false, ranges
		case "nil":
			recordRange()
			return nil, ranges
		}
		obj := typesObject(fs, c)
		if obj != nil {
			if v, state := constPlainValue(obj); state == plainOK {
				recordRange()
				return v, ranges
			} else if state == plainBig {
				return mkExpr("bigint", ""), ranges
			}
			ref := fs.refForObject(obj)
			if ref != "" {
				ex.recordBoundCandidate(obj, nested)
				return mkExpr("ref", ref), ranges
			}
		}
		return mkExpr("other", ""), ranges
	case *ast.SelectorExpr:
		obj := typesObject(fs, c.Sel)
		if obj != nil {
			if v, state := constPlainValue(obj); state == plainOK {
				recordRange()
				return v, ranges
			} else if state == plainBig {
				return mkExpr("bigint", ""), ranges
			}
			ref := fs.refForObject(obj)
			if ref != "" {
				ex.recordBoundCandidate(obj, nested)
				return mkExpr("ref", ref), ranges
			}
		}
		return mkExpr("other", ""), ranges
	case *ast.FuncLit:
		return mkExpr("function", ""), ranges
	case *ast.CompositeLit:
		if idx, pa, ok := fs.matchConstructor(e); ok {
			return ex.nodeExpr(e, idx, pa, segs, nested, mkExpr)
		}
		return ex.compositeValueImpl(c, segs, nested)
	case *ast.CallExpr:
		if idx, pa, ok := fs.matchConstructor(e); ok {
			return ex.nodeExpr(e, idx, pa, segs, nested, mkExpr)
		}
		m := mkExpr("call", fs.calleeRef(c.Fun))
		if args := fs.typeArgs(c.Fun); len(args) > 0 {
			m["typeArgs"] = args
		}
		return m, ranges
	default:
		return mkExpr("other", ""), ranges
	}
}

// nodeExpr builds a nested-node $expr for a tracked constructor call/literal.
func (ex *extractor) nodeExpr(e ast.Expr, idx int, propsArg int, segs []any, nested []any, mkExpr func(kind, ref string) map[string]any) (any, []PropRange) {
	var (
		propsVal any
		ranges   []PropRange
		have     bool
	)
	callSegs := append([]any(nil), segs...)
	switch c := e.(type) {
	case *ast.CallExpr:
		if propsArg >= 0 && propsArg < len(c.Args) {
			propsVal, ranges = ex.extract(c.Args[propsArg], segs, callSegs)
			have = true
		}
	case *ast.CompositeLit:
		propsVal, ranges = ex.compositeValueImpl(c, segs, callSegs)
		have = true
	}
	m := mkExpr("node", "")
	m["constructor"] = map[string]any{"list": "trackedTypes", "index": idx}
	if have {
		m["props"] = propsVal
	}
	return m, ranges
}

func (ex *extractor) compositeValueImpl(lit *ast.CompositeLit, segs []any, nested []any) (any, []PropRange) {
	fs := ex.fs
	var ranges []PropRange
	recordRange := func() {
		if len(segs) > 0 {
			ranges = append(ranges, PropRange{Path: append([]any(nil), segs...), Range: fs.rangeOf(lit.Pos(), lit.End())})
		}
	}
	t := fs.infoTypeOf(lit)
	switch u := t.(type) {
	case *types.Struct:
		recordRange()
		obj := map[string]any{}
		for i, el := range lit.Elts {
			var key string
			var valExpr ast.Expr
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				if id, ok := kv.Key.(*ast.Ident); ok {
					key = id.Name
				} else {
					continue
				}
				valExpr = kv.Value
			} else {
				if i >= u.NumFields() {
					continue
				}
				key = embeddedKeyName(u.Field(i))
				valExpr = el
			}
			stored := storedKey(key)
			v, r := ex.extract(valExpr, appendSeg(segs, stored), nested)
			ranges = append(ranges, r...)
			obj[stored] = v
		}
		return obj, ranges
	case *types.Map:
		recordRange()
		obj := map[string]any{}
		var dynamic []any
		for _, el := range lit.Elts {
			kv, ok := el.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			keyStr, isConst := fs.constStringForm(kv.Key)
			if !isConst {
				text, truncated := fs.textOf(kv)
				d := map[string]any{"$expr": "other", "range": fs.rangeOf(kv.Pos(), kv.End()), "text": text}
				if truncated {
					d["truncated"] = true
				}
				dynamic = append(dynamic, d)
				continue
			}
			stored := storedKey(keyStr)
			v, r := ex.extract(kv.Value, appendSeg(segs, stored), nested)
			ranges = append(ranges, r...)
			obj[stored] = v
		}
		if len(dynamic) > 0 {
			obj["$dynamic"] = dynamic
		}
		return obj, ranges
	case *types.Slice, *types.Array:
		recordRange()
		arr := make([]any, 0, len(lit.Elts))
		for i, el := range lit.Elts {
			v, r := ex.extract(el, appendSeg(segs, i), nested)
			ranges = append(ranges, r...)
			arr = append(arr, v)
		}
		return arr, ranges
	}
	text, truncated := fs.textOf(lit)
	m := map[string]any{"$expr": "other", "range": fs.rangeOf(lit.Pos(), lit.End()), "text": text}
	if truncated {
		m["truncated"] = true
	}
	return m, ranges
}

func appendSeg(segs []any, seg any) []any {
	out := make([]any, len(segs)+1)
	copy(out, segs)
	out[len(segs)] = seg
	return out
}

// storedKey applies key escaping for $-prefixed source keys.
func storedKey(k string) string {
	if strings.HasPrefix(k, "$") {
		return "$" + k
	}
	return k
}

func embeddedKeyName(f *types.Var) string {
	name := f.Name()
	// Embedded field names from go/types are the type name already; strip
	// any package qualifier defensively.
	if i := strings.LastIndex(name, "."); i >= 0 {
		name = name[i+1:]
	}
	return strings.TrimPrefix(name, "*")
}

type litState int

const (
	litNone litState = iota
	litPlain
	litBig // integer outside ±2^53
)

// basicLitValue evaluates a literal: integers outside
// ±2^53 are bigint, never plain floats.
func basicLitValue(lit *ast.BasicLit) (any, litState) {
	switch lit.Kind {
	case token.STRING:
		s, err := strconv.Unquote(lit.Value)
		if err != nil {
			return nil, litNone
		}
		return s, litPlain
	case token.CHAR:
		s, err := strconv.Unquote(lit.Value)
		if err != nil {
			return nil, litNone
		}
		r := []rune(s)
		if len(r) != 1 {
			return nil, litNone
		}
		return float64(r[0]), litPlain
	case token.INT:
		text := strings.ReplaceAll(lit.Value, "_", "")
		if n, err := strconv.ParseInt(text, 0, 64); err == nil {
			if n < -(1<<53) || n > (1<<53) {
				return nil, litBig
			}
			return float64(n), litPlain
		}
		if u, err := strconv.ParseUint(text, 0, 64); err == nil {
			if u > (1 << 53) {
				return nil, litBig
			}
			return float64(u), litPlain
		}
		// Magnitude beyond uint64 is certainly outside ±2^53.
		return nil, litBig
	case token.FLOAT:
		text := strings.ReplaceAll(lit.Value, "_", "")
		f, err := strconv.ParseFloat(text, 64)
		if err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
			return nil, litNone
		}
		return f, litPlain
	}
	return nil, litNone
}

// negatedBasicLit evaluates -lit (through parentheses and repeated
// minus)
func negatedBasicLit(expr ast.Expr) (any, litState) {
	e := unwrapValue(expr)
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.SUB {
		if v, state := negatedBasicLit(u.X); state == litPlain {
			if f, isFloat := v.(float64); isFloat {
				return -f, litPlain
			}
		} else if state == litBig {
			return nil, litBig
		}
		return nil, litNone
	}
	lit, ok := e.(*ast.BasicLit)
	if !ok {
		return nil, litNone
	}
	v, state := basicLitValue(lit)
	if state != litPlain {
		return v, state
	}
	switch lit.Kind {
	case token.INT, token.FLOAT, token.CHAR:
		if f, isFloat := v.(float64); isFloat {
			return -f, litPlain
		}
	}
	return nil, litNone
}

type constState int

const (
	plainOK constState = iota
	plainBig
	plainNone
)

// constPlainValue converts a *types.Const to a plain JSON value.
func constPlainValue(obj types.Object) (any, constState) {
	c, ok := obj.(*types.Const)
	if !ok || c.Val() == nil {
		return nil, plainNone
	}
	return constValuePlain(c.Val())
}

func constValuePlain(v constant.Value) (any, constState) {
	switch v.Kind() {
	case constant.String:
		return constant.StringVal(v), plainOK
	case constant.Bool:
		return constant.BoolVal(v), plainOK
	case constant.Int:
		if i, exact := constant.Int64Val(v); exact {
			if i >= -(1<<53) && i <= (1<<53) {
				return float64(i), plainOK
			}
			return nil, plainBig
		}
		return nil, plainBig
	case constant.Float:
		f, exact := constant.Float64Val(v)
		if !exact || math.IsInf(f, 0) || math.IsNaN(f) {
			return nil, plainNone
		}
		return f, plainOK
	}
	return nil, plainNone
}

// constKeyString formats a constant map key
func constKeyString(v constant.Value) string {
	switch v.Kind() {
	case constant.String:
		return constant.StringVal(v)
	case constant.Bool:
		if constant.BoolVal(v) {
			return "true"
		}
		return "false"
	case constant.Int:
		return v.ExactString()
	case constant.Float:
		f, _ := constant.Float64Val(v)
		return strconv.FormatFloat(f, 'g', -1, 64)
	}
	return v.String()
}

func (ex *extractor) recordBoundCandidate(obj types.Object, nested []any) {
	fs := ex.fs
	if _, isFunc := obj.(*types.Func); !isFunc {
		return
	}
	work := fs.byPos[obj.Pos()]
	if work == nil || work.rec.Primitive != "function" {
		return
	}
	// R5 applies to plain top-level functions only (no receiver): the
	// primitive check above excludes methods; bound funcs are funcs whose
	// spec is a FuncDecl without receiver.
	fd, ok := work.spec.(*ast.FuncDecl)
	if !ok || fd.Recv != nil {
		return
	}
	var nestedCopy []any
	if len(nested) > 0 {
		nestedCopy = append([]any(nil), nested...)
	}
	fs.boundCandidates[work.id] = boundCandidate{ownerID: ex.owner.id, nested: nestedCopy}
}

// refForObject resolves an object to a declaration id or ext: reference.
func (fs *fileState) refForObject(obj types.Object) string {
	if obj == nil || obj.Pkg() == nil {
		return ""
	}
	if _, isBuiltin := obj.(*types.Builtin); isBuiltin {
		return ""
	}
	if w := fs.declByObject(obj); w != nil {
		return w.id
	}
	return extref.Of(obj.Pkg().Path(), obj.Name())
}

// declByObject finds the declWork for an object via the global registry.
// go/packages shares one FileSet across the load, so fs.fset resolves
// positions from every loaded package.
func (fs *fileState) declByObject(obj types.Object) *declWork {
	if fs.fset == nil {
		return nil
	}
	tf := fs.fset.File(obj.Pos())
	if tf == nil {
		return nil
	}
	return fs.h.declRegistry[declKey(tf.Name(), tf.Offset(obj.Pos()))]
}

// constValue returns the go/types constant value of an expression, if any.
func (fs *fileState) constValue(expr ast.Expr) constant.Value {
	if fs.info == nil {
		return nil
	}
	tv, ok := fs.info.Types[expr]
	if !ok {
		return nil
	}
	return tv.Value
}

func typesObject(fs *fileState, id *ast.Ident) types.Object {
	if fs.info == nil {
		return nil
	}
	return fs.info.Uses[id]
}

func (fs *fileState) calleeRef(fun ast.Expr) string {
	if fs.info == nil {
		return ""
	}
	for {
		if ix, ok := fun.(*ast.IndexExpr); ok {
			fun = ix.X
			continue
		}
		if ix, ok := fun.(*ast.IndexListExpr); ok {
			fun = ix.X
			continue
		}
		break
	}
	var obj types.Object
	switch f := fun.(type) {
	case *ast.Ident:
		obj = fs.info.Uses[f]
	case *ast.SelectorExpr:
		// Method callees live in Selections, not Uses.
		if sel, ok := fs.info.Selections[f]; ok && sel != nil {
			obj = sel.Obj()
		} else {
			obj = fs.info.Uses[f.Sel]
		}
	}
	if obj == nil {
		return ""
	}
	return fs.refForObject(obj)
}

// typeArgs returns the explicit type arguments of an instantiated
// callee: a ref $expr for each argument naming a type, other
// $expr otherwise. Index expressions that are not instantiations
// (indexing a slice or map of funcs) give none.
func (fs *fileState) typeArgs(fun ast.Expr) []any {
	if fs.info == nil {
		return nil
	}
	var indices []ast.Expr
	switch ix := fun.(type) {
	case *ast.IndexExpr:
		indices = []ast.Expr{ix.Index}
	case *ast.IndexListExpr:
		indices = ix.Indices
	default:
		return nil
	}
	out := make([]any, 0, len(indices))
	for _, idx := range indices {
		tv, ok := fs.info.Types[idx]
		if !ok || !tv.IsType() {
			return nil
		}
		text, truncated := fs.textOf(idx)
		m := map[string]any{"$expr": "other", "range": fs.rangeOf(idx.Pos(), idx.End()), "text": text}
		if truncated {
			m["truncated"] = true
		}
		var obj types.Object
		switch t := idx.(type) {
		case *ast.Ident:
			obj = fs.info.Uses[t]
		case *ast.SelectorExpr:
			obj = fs.info.Uses[t.Sel]
		}
		if obj != nil {
			if ref := fs.refForObject(obj); ref != "" {
				m["$expr"] = "ref"
				m["ref"] = ref
			}
		}
		out = append(out, m)
	}
	return out
}

func (fs *fileState) infoTypeOf(lit *ast.CompositeLit) types.Type {
	if fs.info == nil {
		return nil
	}
	t := fs.info.TypeOf(lit.Type)
	if t == nil {
		t = fs.info.TypeOf(lit)
	}
	if t == nil {
		return nil
	}
	return t.Underlying()
}
