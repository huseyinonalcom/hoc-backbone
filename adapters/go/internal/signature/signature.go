package signature

import (
	"fmt"
	"go/ast"
	"go/types"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"golang.org/x/tools/go/packages"

	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/goenv"
	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/normpath"
	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/protocol"
)

// At resolves the tracked signature of the
// trackable function at the request position: the function's
// single result type, formatted for trackedMatch ([*]path.Type,
// or a bare name for builtin types). Resolution failures come
// back in the record's Error field.
func At(req protocol.SignatureRequest) protocol.SignatureRecord {
	fail := func(format string, args ...any) protocol.SignatureRecord {
		return protocol.SignatureRecord{Error: fmt.Sprintf(format, args...)}
	}
	abs := req.Path
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(req.RepoRoot, filepath.FromSlash(abs))
	}
	abs = filepath.Clean(abs)
	content := []byte(req.Text)
	if len(content) == 0 {
		b, err := os.ReadFile(abs)
		if err != nil {
			return fail("cannot read %s: %v", abs, err)
		}
		content = b
	}
	cfg := &packages.Config{
		Mode:    packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedDeps | packages.NeedImports | packages.NeedModule,
		Dir:     filepath.Dir(abs),
		Tests:   true,
		Env:     goenv.Build(req.RepoRoot),
		Overlay: map[string][]byte{},
	}
	if req.Text != "" {
		cfg.Overlay[abs] = content
	}
	pkgs, err := packages.Load(cfg, "file="+abs)
	if err != nil {
		return fail("go/packages load: %v", err)
	}
	var pkg *packages.Package
	var file *ast.File
	for _, p := range pkgs {
		for _, f := range p.Syntax {
			if normpath.Norm(p.Fset.File(f.Pos()).Name()) == normpath.Norm(abs) {
				pkg, file = p, f
				break
			}
		}
		if file != nil {
			break
		}
	}
	if file == nil || pkg == nil || pkg.TypesInfo == nil {
		return fail("no Go package contains %s", abs)
	}
	tf := pkg.Fset.File(file.Pos())
	if req.Line < 1 || req.Line > tf.LineCount() {
		return fail("line %d is out of range for %s", req.Line, abs)
	}
	lineText := lineTextAt(string(content), req.Line-1)
	col := req.Column - 1
	if col < 0 {
		col = 0
	}
	pos := tf.Pos(tf.Offset(tf.LineStart(req.Line)) + offsetOfRune(lineText, col))
	for _, d := range file.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		if pos >= fd.Pos() && pos <= fd.End() {
			return signatureOfFunc(pkg, fd, fail)
		}
	}
	return fail("no function declaration at this position")
}

func signatureOfFunc(pkg *packages.Package, fd *ast.FuncDecl, fail func(string, ...any) protocol.SignatureRecord) protocol.SignatureRecord {
	if fd.Recv != nil {
		return fail("methods cannot be tracked: only top-level functions are tracked")
	}
	obj, _ := pkg.TypesInfo.Defs[fd.Name].(*types.Func)
	if obj == nil {
		return fail("cannot resolve the type of %s", fd.Name.Name)
	}
	sig, _ := obj.Type().(*types.Signature)
	if sig == nil {
		return fail("cannot resolve the signature of %s", fd.Name.Name)
	}
	if sig.Results().Len() != 1 {
		return fail("function %s has %d results; tracked functions need exactly one", fd.Name.Name, sig.Results().Len())
	}
	res := sig.Results().At(0).Type()
	// Unwrap pointers and aliases alternately, as trackedMatch.
	base := res
	isPtr := false
	for {
		base = types.Unalias(base)
		ptr, ok := base.(*types.Pointer)
		if !ok {
			break
		}
		isPtr = true
		base = ptr.Elem()
	}
	named, ok := base.(*types.Named)
	if !ok {
		return fail("result type %s is not a named type", types.TypeString(res, nil))
	}
	name := named.Obj().Name()
	prefix := ""
	if isPtr {
		prefix = "*"
	}
	if p := named.Obj().Pkg(); p != nil {
		return protocol.SignatureRecord{Signature: prefix + p.Path() + "." + name}
	}
	return protocol.SignatureRecord{Signature: prefix + name}
}

// lineTextAt returns the 0-based line of text without its line
// ending ("" when out of range).
func lineTextAt(text string, line int) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if line < 0 || line >= len(lines) {
		return ""
	}
	return strings.TrimSuffix(lines[line], "\r")
}

// offsetOfRune returns the byte offset of the n-th rune (0-based)
// in s, clamped to len(s).
func offsetOfRune(s string, n int) int {
	if n <= 0 {
		return 0
	}
	off := 0
	for i := 0; i < n && off < len(s); i++ {
		_, size := utf8.DecodeRuneInString(s[off:])
		off += size
	}
	return off
}
