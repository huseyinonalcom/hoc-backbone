package harvest

import (
	"crypto/sha256"
	"encoding/hex"
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/normpath"
	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/protocol"
	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/protocol/declid"
	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/protocol/esc"
)

// buildFile is harvest phase 1 for one scoped file: declarations only.
// Props and references run in phase 2 (finishFile) once every file's
// declarations exist, so cross-file references resolve.
func (h *harvester) buildFile(pkg *packages.Package, sf FileInput) {
	fs := &fileState{
		h:               h,
		pkg:             pkg,
		input:           sf,
		info:            pkg.TypesInfo,
		byPos:           map[token.Pos]*declWork{},
		byName:          map[string]*declWork{},
		boundCandidates: map[string]boundCandidate{},
		refCounts:       map[string]int{},
	}
	var syntaxFile *ast.File
	for _, syn := range pkg.Syntax {
		f := pkg.Fset.File(syn.Pos())
		if f != nil && normpath.Norm(f.Name()) == normpath.Norm(sf.Abs) {
			syntaxFile = syn
			fs.fset = pkg.Fset
			break
		}
	}
	if syntaxFile == nil {
		return
	}
	fs.file = syntaxFile
	content, err := os.ReadFile(sf.Abs)
	if err != nil {
		fs.unreadable = err
		h.fileStates = append(h.fileStates, fs)
		return
	}
	fs.content = content
	h.fileStates = append(h.fileStates, fs)
	fs.buildDecls()
}

// declKey returns the global registry key for a declaration name position.
func declKey(absFile string, offset int) string {
	return absFile + "\x00" + strconv.Itoa(offset)
}

func (fs *fileState) finalName(raw string) string {
	// raw is already escaped structural form; dedupe with @k.
	if fs.nameCounts == nil {
		fs.nameCounts = map[string]int{}
	}
	fs.nameCounts[raw]++
	if n := fs.nameCounts[raw]; n > 1 {
		return raw + "@" + strconv.Itoa(n)
	}
	return raw
}

func (fs *fileState) addDecl(w *declWork) {
	// w.rec.Name must already be final-escaped (without @k); finalName
	// appends the suffix when needed.
	w.rec.Name = fs.finalName(w.rec.Name)
	tf := fs.fset.File(w.namePos)
	abs := ""
	offset := 0
	if tf != nil {
		abs = tf.Name()
		offset = tf.Offset(w.namePos)
	}
	w.id = declid.Of(fs.input.Rel, w.rec.Name)
	fs.decls = append(fs.decls, w)
	fs.byName[w.rec.Name] = w
	fs.byPos[w.namePos] = w
	if abs != "" {
		fs.h.declRegistry[declKey(abs, offset)] = w
	}
}

func (fs *fileState) buildDecls() {
	for _, decl := range fs.file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			fs.funcDecl(d)
		case *ast.GenDecl:
			switch d.Tok {
			case token.IMPORT:
				for _, spec := range d.Specs {
					fs.importDecl(d, spec.(*ast.ImportSpec))
				}
			case token.TYPE:
				for _, spec := range d.Specs {
					fs.typeDecl(d, spec.(*ast.TypeSpec))
				}
			case token.CONST:
				for _, spec := range d.Specs {
					fs.constDecls(d, spec.(*ast.ValueSpec))
				}
			case token.VAR:
				for _, spec := range d.Specs {
					fs.varDecls(d, spec.(*ast.ValueSpec))
				}
			}
		}
	}
	fs.buildImports()
}

func (fs *fileState) specRange(gen *ast.GenDecl, spec ast.Node) protocol.Range {
	if gen.Lparen == 0 { // single unparenthesised spec: whole GenDecl range
		return fs.rangeOf(gen.Pos(), gen.End())
	}
	return fs.rangeOf(spec.Pos(), spec.End())
}

func (fs *fileState) funcDecl(d *ast.FuncDecl) {
	w := &declWork{
		trackedIdx: -1,
		namePos:    d.Name.NamePos,
		endPos:     d.End(),
		spec:       d,
	}
	var rawName string
	if d.Recv == nil || len(d.Recv.List) == 0 {
		rawName = d.Name.Name
		// Func init() is the init category.
		if d.Name.Name == "init" {
			w.rec.Primitive = "init"
		} else {
			w.rec.Primitive = "function"
		}
		w.rec.Exported = ast.IsExported(d.Name.Name)
	} else {
		base := receiverBaseName(d.Recv.List[0].Type)
		rawName = base + "." + d.Name.Name
		w.rec.Primitive = "method"
		w.rec.Exported = ast.IsExported(d.Name.Name)
	}
	w.rec.Name = esc.Esc(rawName, protocol.ReservedSegment)
	// Method names: receiver part and method part are separate segments
	// joined by a structural dot; escape each part.
	if d.Recv != nil && len(d.Recv.List) > 0 {
		base := receiverBaseName(d.Recv.List[0].Type)
		w.rec.Name = esc.Esc(base, protocol.ReservedSegment) + "." + esc.Esc(d.Name.Name, protocol.ReservedSegment)
	}
	w.rec.Range = fs.rangeOf(d.Pos(), d.End())
	fs.addDecl(w)
}

func receiverBaseName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return receiverBaseName(t.X)
	case *ast.SelectorExpr:
		return t.Sel.Name
	case *ast.IndexExpr:
		return receiverBaseName(t.X)
	case *ast.IndexListExpr:
		return receiverBaseName(t.X)
	}
	return "?"
}

func (fs *fileState) importDecl(gen *ast.GenDecl, spec *ast.ImportSpec) {
	p, _ := strconv.Unquote(spec.Path.Value)
	name := "import:" + esc.Esc(p, protocol.ReservedSegment)
	w := &declWork{
		trackedIdx: -1,
		namePos:    spec.Pos(),
		endPos:     spec.End(),
		spec:       spec,
	}
	w.rec.Name = name
	w.rec.Primitive = "import"
	w.rec.Exported = false
	// A single unparenthesised spec takes the whole GenDecl
	// range (including the import keyword).
	w.rec.Range = fs.specRange(gen, spec)
	fs.addDecl(w)
}

func (fs *fileState) typeDecl(gen *ast.GenDecl, spec *ast.TypeSpec) {
	w := &declWork{
		trackedIdx: -1,
		namePos:    spec.Name.NamePos,
		endPos:     spec.End(),
		spec:       spec,
	}
	w.rec.Name = esc.Esc(spec.Name.Name, protocol.ReservedSegment)
	if _, isIface := spec.Type.(*ast.InterfaceType); isIface {
		w.rec.Primitive = "interface"
	} else {
		w.rec.Primitive = "type"
	}
	w.rec.Exported = ast.IsExported(spec.Name.Name)
	w.rec.Range = fs.specRange(gen, spec)
	if st, isStruct := spec.Type.(*ast.StructType); isStruct {
		w.rec.Fields = fs.structFields(st)
	}
	fs.addDecl(w)
}

// structFields lists the exported fields of a struct type in source
// order. An embedded field is named by its type name.
func (fs *fileState) structFields(st *ast.StructType) []protocol.Field {
	if st.Fields == nil {
		return nil
	}
	var out []protocol.Field
	for _, f := range st.Fields.List {
		typ, _ := fs.textOf(f.Type)
		var tags map[string]string
		if f.Tag != nil {
			if raw, err := strconv.Unquote(f.Tag.Value); err == nil {
				tags = parseStructTag(raw)
			}
		}
		names := make([]string, 0, len(f.Names))
		for _, n := range f.Names {
			names = append(names, n.Name)
		}
		if len(f.Names) == 0 {
			names = append(names, receiverBaseName(f.Type))
		}
		for _, name := range names {
			if !ast.IsExported(name) {
				continue
			}
			out = append(out, protocol.Field{Name: name, Type: typ, Tags: tags})
		}
	}
	return out
}

// parseStructTag splits a conventional struct tag (key:"value" pairs
// separated by spaces, as reflect.StructTag reads them) into a map.
func parseStructTag(tag string) map[string]string {
	out := map[string]string{}
	for tag != "" {
		i := 0
		for i < len(tag) && tag[i] == ' ' {
			i++
		}
		tag = tag[i:]
		if tag == "" {
			break
		}
		i = 0
		for i < len(tag) && tag[i] > ' ' && tag[i] != ':' && tag[i] != '"' && tag[i] != 0x7f {
			i++
		}
		if i == 0 || i+1 >= len(tag) || tag[i] != ':' || tag[i+1] != '"' {
			break
		}
		name := tag[:i]
		tag = tag[i+1:]
		i = 1
		for i < len(tag) && tag[i] != '"' {
			if tag[i] == '\\' {
				i++
			}
			i++
		}
		if i >= len(tag) {
			break
		}
		value, err := strconv.Unquote(tag[:i+1])
		if err != nil {
			break
		}
		out[name] = value
		tag = tag[i+1:]
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (fs *fileState) constDecls(gen *ast.GenDecl, spec *ast.ValueSpec) {
	for _, name := range spec.Names {
		w := &declWork{
			trackedIdx: -1,
			namePos:    name.NamePos,
			endPos:     spec.End(),
			spec:       spec,
		}
		w.rec.Name = esc.Esc(name.Name, protocol.ReservedSegment)
		w.rec.Primitive = "const"
		w.rec.Exported = ast.IsExported(name.Name)
		w.rec.Range = fs.specRange(gen, spec)
		fs.addDecl(w)
	}
}

func (fs *fileState) varDecls(gen *ast.GenDecl, spec *ast.ValueSpec) {
	rng := fs.specRange(gen, spec)
	for i, name := range spec.Names {
		var value ast.Expr
		if len(spec.Values) == len(spec.Names) {
			value = spec.Values[i]
		}
		w := &declWork{
			trackedIdx: -1,
			namePos:    name.NamePos,
			endPos:     spec.End(),
			spec:       spec,
			valueExpr:  value,
		}
		w.rec.Name = esc.Esc(name.Name, protocol.ReservedSegment)
		w.rec.Exported = ast.IsExported(name.Name)
		w.rec.Range = rng
		if value != nil {
			fs.classifyVarValue(w, value)
		} else {
			w.rec.Primitive = "var"
		}
		fs.addDecl(w)
		// R7 members for plain-var containers (not node containers).
		if w.rec.Primitive == "var" && value != nil {
			fs.collectMembers(w, value, name.Name)
		}
	}
}

// classifyVarValue applies R1/R2 to a var initializer.
func (fs *fileState) classifyVarValue(w *declWork, value ast.Expr) {
	unwrapped := unwrapValue(value)
	if _, isLit := unwrapped.(*ast.FuncLit); isLit {
		w.rec.Primitive = "function"
		return
	}
	if idx, pa, ok := fs.matchConstructor(value); ok {
		w.rec.Primitive = "node"
		w.trackedIdx = idx
		w.propsArg = pa
		w.rec.Tracked = &protocol.EntryRef{List: "trackedTypes", Index: idx}
		return
	}
	w.rec.Primitive = "var"
}

// unwrapValue strips parentheses and & on composite literals/calls (R3).
func unwrapValue(e ast.Expr) ast.Expr {
	for {
		switch t := e.(type) {
		case *ast.ParenExpr:
			e = t.X
		case *ast.UnaryExpr:
			if t.Op.String() == "&" {
				e = t.X
				continue
			}
			return e
		default:
			return e
		}
	}
}

// matchConstructor reports whether expr is a tracked constructor call,
//
// returning the trackedTypes index and the inferred props argument index.
func (fs *fileState) matchConstructor(expr ast.Expr) (int, int, bool) {
	e := unwrapValue(expr)
	switch c := e.(type) {
	case *ast.CallExpr:
		fn := c.Fun
		for {
			if ix, ok := fn.(*ast.IndexExpr); ok {
				fn = ix.X
				continue
			}
			if ix, ok := fn.(*ast.IndexListExpr); ok {
				fn = ix.X
				continue
			}
			break
		}
		var obj types.Object
		switch f := fn.(type) {
		case *ast.Ident:
			if fs.info != nil {
				obj = fs.info.Uses[f]
			}
		case *ast.SelectorExpr:
			if fs.info != nil {
				obj = fs.info.Uses[f.Sel]
			}
		}
		// Synthesizes constructors only for receiver-less
		// functions; a same-named method must not match.
		if fnObj, ok := obj.(*types.Func); ok && fnObj.Pkg() != nil &&
			fnObj.Signature() != nil && fnObj.Signature().Recv() == nil {
			key := fnObj.Pkg().Path() + "\x00" + fnObj.Name()
			idx, found := fs.h.trackedByFunc[key]
			return idx, fs.h.propsArgByFunc[key], found
		}
	}
	return -1, 0, false
}

// collectMembers creates R7 member declarations for direct func-literal
// fields of a top-level composite literal container.
func (fs *fileState) collectMembers(container *declWork, value ast.Expr, varName string) {
	lit, ok := unwrapValue(value).(*ast.CompositeLit)
	if !ok {
		return
	}
	varEsc := esc.Esc(varName, protocol.ReservedSegment)
	switch lit.Type.(type) {
	default:
		// Struct, slice/array, and map literals are distinguished by the
		// element shapes below; unkeyed struct elements have no field
		// names and yield no members.
	}
	// Slice/array of structs.
	isSlice := false
	if _, ok := sliceElemType(fs.info, lit); ok {
		isSlice = true
	}
	_ = isSlice
	if fs.isSliceLit(lit) {
		for i, el := range lit.Elts {
			if inner, ok := unwrapValue(el).(*ast.CompositeLit); ok {
				fs.structMembers(container, inner, varEsc+"["+strconv.Itoa(i)+"]", varName)
			}
		}
		return
	}
	if fs.isMapLit(lit) {
		for _, el := range lit.Elts {
			kv, ok := el.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			keyStr, ok := fs.constStringForm(kv.Key)
			if !ok {
				continue
			}
			if inner, ok := unwrapValue(kv.Value).(*ast.CompositeLit); ok {
				fs.structMembers(container, inner, varEsc+"["+esc.Esc(keyStr, protocol.ReservedMemberKey)+"]", varName)
			}
		}
		return
	}
	fs.structMembers(container, lit, varEsc, varName)
}

func (fs *fileState) structMembers(container *declWork, lit *ast.CompositeLit, prefix, varName string) {
	for i, el := range lit.Elts {
		var fieldName string
		var value ast.Expr
		if kv, isKV := el.(*ast.KeyValueExpr); isKV {
			keyIdent, ok := kv.Key.(*ast.Ident)
			if !ok {
				continue
			}
			fieldName = keyIdent.Name
			value = kv.Value
		} else {
			// Unkeyed element: the declared field name comes from
			// the struct type.
			st, ok := structTypeOf(fs.info, lit)
			if !ok || i >= st.NumFields() {
				continue
			}
			fieldName = st.Field(i).Name()
			value = el
		}
		fnLit, ok := unwrapValue(value).(*ast.FuncLit)
		if !ok {
			continue
		}
		w := &declWork{
			trackedIdx: -1,
			namePos:    fnLit.Pos(),
			endPos:     fnLit.End(),
			spec:       fnLit,
			memberOf:   container.id,
		}
		w.rec.Name = prefix + "." + esc.Esc(fieldName, protocol.ReservedMemberKey)
		w.rec.Primitive = "function"
		w.rec.Exported = container.rec.Exported
		w.rec.Member = true
		w.rec.Container = esc.Esc(varName, protocol.ReservedSegment)
		// A member's range is the keyed element (or the
		// unkeyed element), not the func literal.
		w.rec.Range = fs.rangeOf(el.Pos(), el.End())
		fs.addDecl(w)
		// Keyed by the full member name so slice/map elements with
		// the same field name do not overwrite each other.
		fs.h.memberIndex[container.id+"\x00"+w.rec.Name] = w
	}
}

func structTypeOf(info *types.Info, lit *ast.CompositeLit) (*types.Struct, bool) {
	if info == nil {
		return nil, false
	}
	t := info.TypeOf(lit)
	if t == nil {
		return nil, false
	}
	st, ok := t.Underlying().(*types.Struct)
	return st, ok
}

func (fs *fileState) isSliceLit(lit *ast.CompositeLit) bool {
	if fs.info == nil {
		return false
	}
	t := fs.info.TypeOf(lit.Type)
	if t == nil {
		t = fs.info.TypeOf(lit)
	}
	_, ok := underlying(t).(*types.Slice)
	if !ok {
		_, ok = underlying(t).(*types.Array)
	}
	return ok
}

func (fs *fileState) isMapLit(lit *ast.CompositeLit) bool {
	if fs.info == nil {
		return false
	}
	t := fs.info.TypeOf(lit.Type)
	if t == nil {
		t = fs.info.TypeOf(lit)
	}
	_, ok := underlying(t).(*types.Map)
	return ok
}

func sliceElemType(info *types.Info, lit *ast.CompositeLit) (types.Type, bool) {
	if info == nil {
		return nil, false
	}
	t := info.TypeOf(lit)
	switch u := underlying(t).(type) {
	case *types.Slice:
		return u.Elem(), true
	case *types.Array:
		return u.Elem(), true
	}
	return nil, false
}

func underlying(t types.Type) types.Type {
	if t == nil {
		return nil
	}
	return t.Underlying()
}

// constStringForm returns the string form of a constant map key.
func (fs *fileState) constStringForm(expr ast.Expr) (string, bool) {
	v := fs.constValue(expr)
	if v == nil {
		return "", false
	}
	return constKeyString(v), true
}

func (fs *fileState) buildImports() {
	for _, imp := range fs.file.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		rec := protocol.Import{
			File:      fs.input.Rel,
			Range:     fs.rangeOf(imp.Pos(), imp.End()),
			Specifier: p,
		}
		if target, ok := fs.h.pkgByPath[p]; ok {
			if dir := packageDirInRepo(fs.h.root, target); dir != "" {
				rec.Resolved = dir
			} else {
				rec.External = p
				// An in-repo package that failed to load
				// (error package) is a missing dependency, not a
				// healthy external import.
				if len(target.Errors) > 0 && modulePackageDirInRepo(fs.h.root, target) != "" {
					rng := rec.Range
					fs.h.loadDiags = append(fs.h.loadDiags, Diagnostic{
						ID: "backbone/harvest/dependency-missing", File: fs.input.Rel,
						Range: &rng, Detail: p,
					})
				}
			}
		} else {
			rec.Unresolved = true
			rng := rec.Range
			fs.h.loadDiags = append(fs.h.loadDiags, Diagnostic{
				ID: "backbone/harvest/dependency-missing", File: fs.input.Rel,
				Range: &rng, Detail: p,
			})
		}
		fs.imports = append(fs.imports, rec)
		fs.h.imports = append(fs.h.imports, rec)
	}
}

// modulePackageDirInRepo returns the repo-relative directory of
// pkg's module package (from Module.Dir + import-path suffix) when
// it lies inside root, else "".
func modulePackageDirInRepo(root string, pkg *packages.Package) string {
	mod := pkg.Module
	if mod == nil || mod.Dir == "" {
		return ""
	}
	sub := strings.TrimPrefix(pkg.PkgPath, mod.Path)
	dir := filepath.Join(mod.Dir, filepath.FromSlash(strings.TrimPrefix(sub, "/")))
	rel, err := filepath.Rel(root, dir)
	if err != nil || strings.HasPrefix(filepath.ToSlash(rel), "../") {
		return ""
	}
	return filepath.ToSlash(rel)
}

func packageDirInRepo(root string, pkg *packages.Package) string {
	var dir string
	if len(pkg.GoFiles) > 0 {
		dir = filepath.Dir(pkg.GoFiles[0])
	} else if len(pkg.CompiledGoFiles) > 0 {
		dir = filepath.Dir(pkg.CompiledGoFiles[0])
	} else {
		return ""
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil || strings.HasPrefix(filepath.ToSlash(rel), "../") {
		return ""
	}
	return filepath.ToSlash(rel)
}

// contentHashOf formats a file content hash.
func contentHashOf(content []byte) string {
	sum := sha256.Sum256(content)
	return "sha256:" + hex.EncodeToString(sum[:])
}
