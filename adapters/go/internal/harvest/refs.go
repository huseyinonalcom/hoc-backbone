package harvest

import (
	"go/ast"
	"go/types"

	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/protocol"
	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/protocol/esc"
)

// Reference collection. Only
// occurrences resolving to a scoped declaration are recorded; the kernel
// applies the eligibility filter, chain rule, and helper following.

type refCtx struct {
	from      *declWork
	nested    []any // props path of innermost nested constructor call (nil = none)
	propsPath []any // accumulated props path; nil when not in a props region
	frozen    bool  // inside a function body within props: path no longer extends
	inFun     bool  // inside a callee expression (via = call)
	off       bool  // dynamic form: record nothing
}

type chainState struct {
	id    int
	count int
}

type refWalker struct {
	fs  *fileState
	seq int
}

func (fs *fileState) collectRefs() {
	w := &refWalker{fs: fs}
	for _, decl := range fs.file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			work := fs.byPos[d.Name.NamePos]
			if work == nil {
				work = fs.byPos[d.Pos()]
			}
			if d.Body != nil && work != nil {
				w.walkStmts(d.Body.List, refCtx{from: work})
			}
		case *ast.GenDecl:
			if d.Tok.String() == "import" || d.Tok.String() == "type" {
				continue
			}
			for _, spec := range d.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				var from *declWork
				if len(vs.Names) > 0 {
					from = fs.byPos[vs.Names[0].NamePos]
				}
				if from == nil {
					continue
				}
				ctx := refCtx{from: from}
				if len(vs.Values) == len(vs.Names) {
					for i, v := range vs.Values {
						c := ctx
						if nm := vs.Names[i]; nm != nil {
							if fw := fs.byPos[nm.NamePos]; fw != nil {
								c.from = fw
							}
						}
						if from.trackedIdx >= 0 {
							c.propsPath = []any{}
						}
						w.walkExpr(v, c, nil)
					}
				} else {
					for _, v := range vs.Values {
						c := ctx
						if from.trackedIdx >= 0 {
							c.propsPath = []any{}
						}
						w.walkExpr(v, c, nil)
					}
				}
			}
		}
	}
}

func (w *refWalker) record(ctx refCtx, spine *chainState, id *ast.Ident, targetID string) {
	if ctx.off || ctx.from == nil || targetID == "" {
		return
	}
	var chainID, index int
	if spine != nil {
		chainID = spine.id
		index = spine.count
		spine.count++
	} else {
		w.seq++
		chainID = w.seq
		index = 0
	}
	via := "reference"
	if ctx.inFun {
		via = "call"
	}
	var nested any
	if len(ctx.nested) > 0 {
		nested = append([]any(nil), ctx.nested...)
	}
	w.fs.refs = append(w.fs.refs, protocol.AdapterReference{
		From:       ctx.from.rec.Name,
		FromNested: nested,
		To:         targetID,
		Range:      w.fs.rangeOf(id.Pos(), id.End()),
		Via:        via,
		Chain:      chainID,
		Index:      index,
	})
	w.fs.refCounts[targetID]++
}

// selObject returns the object a selector denotes: method selections live
// in types.Info.Selections, not Uses.
func (w *refWalker) selObject(c *ast.SelectorExpr) types.Object {
	if w.fs.info == nil {
		return nil
	}
	if sel, ok := w.fs.info.Selections[c]; ok && sel != nil {
		return sel.Obj()
	}
	return w.fs.info.Uses[c.Sel]
}

// receiverTypeString renders the static type of a selector receiver
// expression. Plain identifiers carry no Types entry, so their object
// type is used; types.TypeString renders package paths verbatim.
func (w *refWalker) receiverTypeString(x ast.Expr) string {
	if w.fs.info == nil {
		return ""
	}
	qual := func(p *types.Package) string { return p.Path() }
	switch e := x.(type) {
	case *ast.Ident:
		if obj := w.fs.info.Uses[e]; obj != nil && obj.Type() != nil {
			return types.TypeString(obj.Type(), qual)
		}
	case *ast.SelectorExpr:
		if obj := w.selObject(e); obj != nil {
			if _, isFunc := obj.(*types.Func); !isFunc && obj.Type() != nil {
				return types.TypeString(obj.Type(), qual)
			}
		}
	case *ast.ParenExpr:
		return w.receiverTypeString(e.X)
	}
	if tv, ok := w.fs.info.Types[x]; ok && tv.Type != nil {
		return types.TypeString(tv.Type, qual)
	}
	return ""
}

// targetFor resolves an object to a scoped declaration id (rules 1-2).
func (w *refWalker) targetFor(obj types.Object) string {
	if obj == nil {
		return ""
	}
	if _, isBuiltin := obj.(*types.Builtin); isBuiltin {
		return ""
	}
	work := w.fs.declByObject(obj)
	if work == nil {
		return ""
	}
	return work.id
}

// rule3Member resolves a selector occurrence V.F (or V[i].F, V[k].F
// with a constant index) to the like-named member of the
// package-level var V. The index segments are part of
// the member name, so slice/map elements never collide.
func (w *refWalker) rule3Member(x ast.Expr, field string) string {
	root := x
	var segs []string // index segments, innermost first
	for {
		switch t := root.(type) {
		case *ast.IndexExpr:
			key, ok := w.fs.constStringForm(t.Index)
			if !ok {
				return ""
			}
			segs = append(segs, "["+esc.Esc(key, protocol.ReservedMemberKey)+"]")
			root = t.X
		case *ast.SelectorExpr, *ast.IndexListExpr:
			// Only a plain var (through constant indexes) names a
			// member container.
			return ""
		default:
			goto done
		}
	}
done:
	id, ok := root.(*ast.Ident)
	if !ok || w.fs.info == nil {
		return ""
	}
	obj := w.fs.info.Uses[id]
	if obj == nil {
		return ""
	}
	work := w.fs.declByObject(obj)
	if work == nil {
		return ""
	}
	name := esc.Esc(id.Name, protocol.ReservedSegment)
	for i := len(segs) - 1; i >= 0; i-- {
		name += segs[i]
	}
	name += "." + esc.Esc(field, protocol.ReservedMemberKey)
	if m, ok := w.fs.h.memberIndex[work.id+"\x00"+name]; ok {
		return m.id
	}
	return ""
}

func (w *refWalker) walkExpr(e ast.Expr, ctx refCtx, spine *chainState) {
	if e == nil {
		return
	}
	switch c := e.(type) {
	case *ast.Ident:
		if w.fs.info == nil {
			return
		}
		w.record(ctx, spine, c, w.targetFor(w.fs.info.Uses[c]))
	case *ast.SelectorExpr:
		// Property-access chain spine: X continues the chain when it is an
		// identifier or another selector; anything else ends the chain.
		var selSpine *chainState
		switch c.X.(type) {
		case *ast.Ident, *ast.SelectorExpr:
			selSpine = spine
			if selSpine == nil {
				w.seq++
				selSpine = &chainState{id: w.seq}
			}
			w.walkExpr(c.X, ctx, selSpine)
		default:
			w.walkExpr(c.X, ctx, nil)
		}
		if w.fs.info == nil {
			return
		}
		target := w.rule3Member(c.X, c.Sel.Name)
		if target == "" {
			target = w.targetFor(w.selObject(c))
		}
		w.record(ctx, selSpine, c.Sel, target)
	case *ast.CallExpr:
		w.walkCall(c, ctx)
	case *ast.CompositeLit:
		w.walkComposite(c, ctx)
	case *ast.FuncLit:
		w.walkFuncLit(c, ctx)
	case *ast.IndexExpr:
		// An index ends a property-access chain. In callee
		// position the whole form is dynamic: record nothing.
		inner := ctx
		if ctx.inFun {
			inner.off = true
		}
		w.walkExpr(c.X, inner, nil)
		w.walkExpr(c.Index, refCtx{from: ctx.from, nested: ctx.nested}, nil)
	case *ast.IndexListExpr:
		// Generic instantiation: X is a value, indices are type arguments.
		w.walkExpr(c.X, ctx, spine)
	case *ast.ParenExpr:
		w.walkExpr(c.X, ctx, spine)
	case *ast.StarExpr:
		w.walkExpr(c.X, ctx, nil)
	case *ast.UnaryExpr:
		w.walkExpr(c.X, ctx, nil)
	case *ast.BinaryExpr:
		w.walkExpr(c.X, refCtx{from: ctx.from, nested: ctx.nested}, nil)
		w.walkExpr(c.Y, refCtx{from: ctx.from, nested: ctx.nested}, nil)
	case *ast.TypeAssertExpr:
		w.walkExpr(c.X, ctx, nil)
	case *ast.SliceExpr:
		w.walkExpr(c.X, refCtx{from: ctx.from, nested: ctx.nested}, nil)
		w.walkExpr(c.Low, refCtx{from: ctx.from, nested: ctx.nested}, nil)
		w.walkExpr(c.High, refCtx{from: ctx.from, nested: ctx.nested}, nil)
		w.walkExpr(c.Max, refCtx{from: ctx.from, nested: ctx.nested}, nil)
	case *ast.KeyValueExpr:
		w.walkExpr(c.Key, ctx, nil)
		w.walkExpr(c.Value, ctx, nil)
	default:
		// Expression kinds without value occurrences we track (channel
		// ops are covered by UnaryExpr; anything else carries none).
	}
}

func (w *refWalker) walkCall(c *ast.CallExpr, ctx refCtx) {
	if _, _, isCtor := w.fs.matchConstructor(c); isCtor {
		// The defining constructor's callee is not an occurrence.
		// In a props region, occurrences in the
		// arguments belong to the nested node at this path.
		inner := ctx
		if ctx.propsPath != nil && !ctx.frozen {
			inner.nested = append([]any(nil), ctx.propsPath...)
		}
		inner.inFun = false
		for _, arg := range c.Args {
			w.walkExpr(arg, inner, nil)
		}
		return
	}
	funCtx := ctx
	funCtx.inFun = true
	w.seq++
	spine := &chainState{id: w.seq}
	w.walkExpr(c.Fun, funCtx, spine)
	for _, arg := range c.Args {
		actx := ctx
		actx.inFun = false
		w.walkExpr(arg, actx, nil)
	}
}

func (w *refWalker) walkComposite(lit *ast.CompositeLit, ctx refCtx) {
	// Constructor literals: occurrences inside belong to the nested node
	// at this props path.
	if _, _, isCtor := w.fs.matchConstructor(lit); isCtor && ctx.propsPath != nil && !ctx.frozen {
		ctx.nested = append([]any(nil), ctx.propsPath...)
	}
	isStruct := false
	isMap := false
	if w.fs.info != nil {
		switch w.fs.infoTypeOf(lit).(type) {
		case *types.Struct:
			isStruct = true
		case *types.Map:
			isMap = true
		}
	}
	for i, el := range lit.Elts {
		if kv, ok := el.(*ast.KeyValueExpr); ok {
			child := ctx
			if ctx.propsPath != nil && !ctx.frozen {
				if isStruct {
					if id, ok := kv.Key.(*ast.Ident); ok {
						child.propsPath = appendSeg(ctx.propsPath, storedKey(id.Name))
					}
				} else if isMap {
					if ks, ok := w.fs.constStringForm(kv.Key); ok {
						child.propsPath = appendSeg(ctx.propsPath, storedKey(ks))
					} else {
						child.frozen = true
					}
				} else {
					child.frozen = true
				}
			}
			// Struct field keys are not occurrences; map keys are values.
			if !isStruct {
				w.walkExpr(kv.Key, child, nil)
			}
			w.walkExpr(kv.Value, child, nil)
			continue
		}
		child := ctx
		if ctx.propsPath != nil && !ctx.frozen {
			child.propsPath = appendSeg(ctx.propsPath, i)
		}
		w.walkExpr(el, child, nil)
	}
}

func (w *refWalker) walkFuncLit(lit *ast.FuncLit, ctx refCtx) {
	inner := ctx
	if work := w.fs.byPos[lit.Pos()]; work != nil && work.rec.Member {
		inner.from = work
	}
	inner.frozen = true
	inner.inFun = false
	// propsPath frozen: occurrences in the body keep the enclosing
	// nested path but no longer extend it.
	w.walkStmts(lit.Body.List, inner)
}

func (w *refWalker) walkStmts(list []ast.Stmt, ctx refCtx) {
	for _, s := range list {
		w.walkStmt(s, ctx)
	}
}

func (w *refWalker) walkStmt(s ast.Stmt, ctx refCtx) {
	switch c := s.(type) {
	case *ast.ExprStmt:
		w.walkExpr(c.X, ctx, nil)
	case *ast.AssignStmt:
		for _, rhs := range c.Rhs {
			w.walkExpr(rhs, ctx, nil)
		}
		for _, lhs := range c.Lhs {
			w.walkAssignTarget(lhs, ctx)
		}
	case *ast.DeclStmt:
		if gd, ok := c.Decl.(*ast.GenDecl); ok {
			for _, spec := range gd.Specs {
				if vs, ok := spec.(*ast.ValueSpec); ok {
					for _, v := range vs.Values {
						w.walkExpr(v, ctx, nil)
					}
				}
			}
		}
	case *ast.ReturnStmt:
		for _, r := range c.Results {
			w.walkExpr(r, ctx, nil)
		}
	case *ast.IfStmt:
		if c.Init != nil {
			w.walkStmt(c.Init, ctx)
		}
		w.walkExpr(c.Cond, ctx, nil)
		w.walkStmts(c.Body.List, ctx)
		if c.Else != nil {
			w.walkStmt(c.Else, ctx)
		}
	case *ast.ForStmt:
		if c.Init != nil {
			w.walkStmt(c.Init, ctx)
		}
		w.walkExpr(c.Cond, ctx, nil)
		w.walkStmts(c.Body.List, ctx)
		if c.Post != nil {
			w.walkStmt(c.Post, ctx)
		}
	case *ast.RangeStmt:
		w.walkExpr(c.X, ctx, nil)
		w.walkStmts(c.Body.List, ctx)
	case *ast.SwitchStmt:
		if c.Init != nil {
			w.walkStmt(c.Init, ctx)
		}
		w.walkExpr(c.Tag, ctx, nil)
		w.walkStmts(c.Body.List, ctx)
	case *ast.TypeSwitchStmt:
		if c.Init != nil {
			w.walkStmt(c.Init, ctx)
		}
		if c.Assign != nil {
			w.walkStmt(c.Assign, ctx)
		}
		w.walkStmts(c.Body.List, ctx)
	case *ast.CaseClause:
		for _, e := range c.List {
			w.walkExpr(e, ctx, nil)
		}
		w.walkStmts(c.Body, ctx)
	case *ast.SelectStmt:
		w.walkStmts(c.Body.List, ctx)
	case *ast.CommClause:
		if c.Comm != nil {
			w.walkStmt(c.Comm, ctx)
		}
		w.walkStmts(c.Body, ctx)
	case *ast.GoStmt:
		w.walkExpr(c.Call, ctx, nil)
	case *ast.DeferStmt:
		w.walkExpr(c.Call, ctx, nil)
	case *ast.IncDecStmt:
		w.walkAssignTarget(c.X, ctx)
	case *ast.SendStmt:
		w.walkExpr(c.Value, ctx, nil)
	case *ast.LabeledStmt:
		w.walkStmt(c.Stmt, ctx)
	case *ast.BlockStmt:
		w.walkStmts(c.List, ctx)
	default:
		// Fallback for statement kinds without value occurrences of
		// interest (EmptyStmt, BranchStmt): nothing to walk.
	}
}

func (w *refWalker) walkAssignTarget(e ast.Expr, ctx refCtx) {
	switch t := e.(type) {
	case *ast.SelectorExpr:
		w.walkExpr(t.X, ctx, nil)
	case *ast.IndexExpr:
		w.walkExpr(t.X, ctx, nil)
		w.walkExpr(t.Index, ctx, nil)
	case *ast.StarExpr:
		w.walkAssignTarget(t.X, ctx)
	case *ast.ParenExpr:
		w.walkAssignTarget(t.X, ctx)
	}
}

var _ = protocol.Range{}
