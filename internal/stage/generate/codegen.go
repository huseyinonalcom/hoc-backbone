// Package codegen runs the generators: one template rendered
// per subject node, merged with the fill regions already written in
// the output, and reported as missing, stale, unfilled, orphan or
// invalid-output results.
package generate

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/atomicwrite"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/canon"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/gitwalk"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/nodectx"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/order"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/predctx"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/predeval"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/predvalidate"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/tmplparse"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/tmplpattern"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/diagnostics"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
)

// Result codes of generator results.
const (
	CodeMissing       = "backbone/codegen/missing"
	CodeStale         = "backbone/codegen/stale"
	CodeUnfilled      = "backbone/codegen/unfilled"
	CodeOrphan        = "backbone/codegen/orphan"
	CodeOutputInvalid = "backbone/codegen/output-invalid"
)

// Input is one codegen pass over the final IR.
type Input struct {
	Root        string
	Doc         *ir.IR
	Cfg         *config.Config
	CliSeverity map[string]string // --severity
	Write       bool              // write missing and stale outputs (LSP full runs)
}

// Run renders every generator and returns its results. Template and
// configuration problems are backbone/config/generator-invalid tool
// errors.
func Run(in Input) ([]ir.Result, error) {
	if in.Cfg == nil || in.Cfg.Codegen == nil || len(in.Cfg.Codegen.Generators) == 0 {
		return nil, nil
	}
	env := newGenEnv(in.Doc, in.Cfg)
	var global *config.TokenShape
	if in.Cfg.Codegen.GlobalConfig != nil {
		global = in.Cfg.Codegen.GlobalConfig.TokenShape
	}
	var out []ir.Result
	produced := map[string]bool{}
	protected := map[string]string{config.FileName: "is the configuration file"}
	for _, g := range in.Cfg.Codegen.Generators {
		protected[g.Template] = "is a generator template"
	}
	var orphanScans []orphanScan
	for i := range in.Cfg.Codegen.Generators {
		g := &in.Cfg.Codegen.Generators[i]
		sev := g.Severity
		if v, ok := in.CliSeverity[g.ID]; ok {
			sev = v
		}
		if sev == "off" {
			continue
		}
		if sev == "" {
			sev = "error"
		}
		shape := g.TokenShape
		if shape == nil {
			shape = global
		}
		run := &genRun{in: in, g: g, sev: sev, env: env, protected: protected, shape: shape}
		res, scan, err := run.run(produced)
		if err != nil {
			return nil, err
		}
		out = append(out, res...)
		if scan != nil {
			orphanScans = append(orphanScans, *scan)
		}
	}
	for _, s := range orphanScans {
		res, err := s.find(in.Root, produced)
		if err != nil {
			return nil, err
		}
		out = append(out, res...)
	}
	return out, nil
}

type genRun struct {
	in        Input
	g         *config.Generator
	sev       string
	env       *genEnv
	shape     *config.TokenShape
	unfilled  *config.Predicate
	protected map[string]string // paths no output may overwrite, with the reason
}

// fillRoots are the roots of an unfilled predicate: the node context
// and the fill region being judged.
var fillRoots = func() map[string]bool {
	out := map[string]bool{"fill": true}
	for r := range nodectx.Roots {
		out[r] = true
	}
	return out
}()

func (r *genRun) invalid(format string, args ...any) error {
	return &diagnostics.ToolError{
		ID:      "backbone/config/generator-invalid",
		Message: fmt.Sprintf("generator %q: %s", r.g.ID, fmt.Sprintf(format, args...)),
	}
}

func (r *genRun) result(code, message string) ir.Result {
	return ir.Result{
		RuleID: r.g.ID, Code: code, Class: diagnostics.ClassRule,
		Severity: r.sev, Source: r.g.Source, Message: message,
	}
}

func (r *genRun) run(produced map[string]bool) ([]ir.Result, *orphanScan, error) {
	g := r.g
	if g.Where != nil {
		if err := predvalidate.Validate(g.Where, nodectx.Roots, r.env.known); err != nil {
			return nil, nil, r.invalid("invalid where predicate: %v", err)
		}
	}
	if g.Unfilled != nil {
		if err := predvalidate.Validate(g.Unfilled, fillRoots, r.env.known); err != nil {
			return nil, nil, r.invalid("invalid unfilled predicate: %v", err)
		}
		r.unfilled = g.Unfilled
	}
	for name, t := range g.Tokens {
		root, err := pathRoot(t.Path)
		if err != nil {
			return nil, nil, r.invalid("token %q: %v", name, err)
		}
		if !nodectx.Roots[root] && !tmplparse.LoopRoots[root] {
			return nil, nil, r.invalid("token %q: path root %q is not available", name, root)
		}
	}
	raw, err := os.ReadFile(filepath.Join(r.in.Root, filepath.FromSlash(g.Template)))
	if err != nil {
		return nil, nil, r.invalid("cannot read template %q: %v", g.Template, err)
	}
	tmpl, err := tmplparse.Parse(normalizeEOL(string(raw)), r.shape, g.Tokens, true)
	if err != nil {
		return nil, nil, r.invalid("template %s:%v", g.Template, err)
	}
	outTmpl, err := tmplparse.Parse(g.Output, r.shape, g.Tokens, false)
	if err != nil {
		return nil, nil, r.invalid("output: %v", err)
	}
	var markers *markerPair
	if hasFill(tmpl) {
		if g.Fill == nil {
			return nil, nil, r.invalid("template has fill regions but the generator sets no fill markers")
		}
		if markers, err = r.parseMarkers(); err != nil {
			return nil, nil, err
		}
	}
	nodes, err := r.env.subjects(g.Subject)
	if err != nil {
		return nil, nil, err
	}
	var out []ir.Result
	owner := map[string]string{}
	for _, n := range nodes {
		scope := nodectx.Build(r.env.ix, n)
		if g.Where != nil && !predeval.Eval(g.Where, scope) {
			continue
		}
		rd := &renderer{tokens: g.Tokens}
		outPath := rd.text(outTmpl, scope)
		msg := checkOutputPath(outPath)
		if msg == "" {
			msg = r.protected[outPath]
		}
		if msg != "" {
			res := r.result(CodeOutputInvalid, fmt.Sprintf("'%s' renders output path %q, which %s.", n.BackboneID, outPath, msg))
			res.BackboneID, res.File = n.BackboneID, n.File
			rng := n.Range
			res.Range = &rng
			out = append(out, res)
			continue
		}
		if prev, dup := owner[outPath]; dup {
			res := r.result(CodeOutputInvalid, fmt.Sprintf("'%s' renders output path %q, which '%s' already renders.", n.BackboneID, outPath, prev))
			res.BackboneID, res.File = n.BackboneID, n.File
			rng := n.Range
			res.Range = &rng
			out = append(out, res)
			continue
		}
		owner[outPath] = n.BackboneID
		produced[outPath] = true
		var segs []segment
		if err := rd.render(tmpl, scope, &segs); err != nil {
			return nil, nil, r.invalid("'%s': %v", n.BackboneID, err)
		}
		res, err := r.reconcile(n, scope, outPath, segs, markers)
		if err != nil {
			return nil, nil, err
		}
		out = append(out, res...)
	}
	re, prefix, tagged := tmplpattern.Pattern(outTmpl)
	if !tagged {
		return out, nil, nil
	}
	return out, &orphanScan{run: r, re: re, prefix: prefix}, nil
}

// reconcile compares one rendered output with the file on disk,
// writes it when Write is set, and reports what is left.
func (r *genRun) reconcile(n *ir.Node, scope *predctx.Context, outPath string, segs []segment, markers *markerPair) ([]ir.Result, error) {
	abs := filepath.Join(r.in.Root, filepath.FromSlash(outPath))
	raw, err := os.ReadFile(abs)
	exists := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, &diagnostics.ToolError{ID: "backbone/tool/io", Message: fmt.Sprintf("cannot read %s: %v", outPath, err)}
	}
	existing := normalizeEOL(string(raw))
	contents := map[string]string{}
	if exists && markers != nil {
		contents = extractFills(existing, segs, markers)
	}
	fresh := compose(segs, contents, markers)
	upToDate := exists && fresh == existing
	if !upToDate && r.in.Write {
		if err := atomicwrite.Write(abs, []byte(fresh)); err != nil {
			return nil, &diagnostics.ToolError{ID: "backbone/tool/io", Message: fmt.Sprintf("cannot write %s: %v", outPath, err)}
		}
		exists, upToDate, existing = true, true, fresh
		if markers != nil {
			contents = extractFills(existing, segs, markers)
		}
	}
	var out []ir.Result
	switch {
	case !exists:
		res := r.result(CodeMissing, fmt.Sprintf("'%s' has no generated file %s.", n.BackboneID, outPath))
		res.BackboneID, res.File = n.BackboneID, n.File
		rng := n.Range
		res.Range = &rng
		return append(out, res), nil
	case !upToDate:
		res := r.result(CodeStale, fmt.Sprintf("%s is out of date with '%s'.", outPath, n.BackboneID))
		res.BackboneID, res.File = n.BackboneID, outPath
		out = append(out, res)
	}
	if markers == nil || r.unfilled == nil {
		return out, nil
	}
	for _, s := range segs {
		if !s.fill {
			continue
		}
		content, ok := contents[s.key]
		if !ok {
			continue
		}
		fill := map[string]any{
			"key":     s.key,
			"content": strings.TrimSpace(content),
			"default": strings.TrimSpace(s.text),
		}
		if !predeval.Eval(r.unfilled, withRoot(scope, "fill", fill)) {
			continue
		}
		res := r.result(CodeUnfilled, fmt.Sprintf("%s: '%s' is not filled in.", outPath, s.key))
		res.BackboneID, res.File = n.BackboneID, outPath
		if off := strings.Index(existing, markers.start(s.key)); off >= 0 {
			line, col := position(existing, off)
			endLine, endCol := position(existing, off+len(markers.start(s.key)))
			res.Range = &ir.Range{Start: ir.Pos{line, col}, End: ir.Pos{endLine, endCol}}
		}
		out = append(out, res)
	}
	return out, nil
}

// checkOutputPath returns why p cannot be an output path, or "".
func checkOutputPath(p string) string {
	switch {
	case p == "":
		return "is empty"
	case strings.Contains(p, "\\"):
		return "contains a backslash"
	case path.IsAbs(p) || filepath.IsAbs(p) || (len(p) >= 2 && p[1] == ':'):
		return "is absolute"
	case path.Clean(p) != p:
		return "is not a clean relative path"
	case p == ".." || strings.HasPrefix(p, "../"):
		return "leaves the repository"
	case p == ".backbone" || strings.HasPrefix(p, ".backbone/"):
		return "is inside .backbone/"
	case p == ".git" || strings.HasPrefix(p, ".git/"):
		return "is inside .git/"
	}
	return ""
}

// segment is rendered text, or a fill region with its default text.
type segment struct {
	text string
	key  string
	fill bool
}

type renderer struct {
	tokens map[string]config.Token
}

func (rd *renderer) resolve(s *predctx.Context, ref string) (any, bool, *config.Token) {
	if t, ok := rd.tokens[ref]; ok {
		v, present, _ := predctx.Resolve(s, t.Path)
		return v, present, &t
	}
	v, present, _ := predctx.Resolve(s, ref)
	return v, present, nil
}

func (rd *renderer) value(s *predctx.Context, ref string) string {
	v, present, t := rd.resolve(s, ref)
	return format(v, present, t)
}

// text renders a template that has no fill regions.
func (rd *renderer) text(nodes []*tmplparse.Node, s *predctx.Context) string {
	var segs []segment
	_ = rd.render(nodes, s, &segs)
	var b strings.Builder
	for _, sg := range segs {
		b.WriteString(sg.text)
	}
	return b.String()
}

func (rd *renderer) render(nodes []*tmplparse.Node, s *predctx.Context, segs *[]segment) error {
	lit := func(t string) {
		if t == "" {
			return
		}
		if k := len(*segs) - 1; k >= 0 && !(*segs)[k].fill {
			(*segs)[k].text += t
			return
		}
		*segs = append(*segs, segment{text: t})
	}
	for _, n := range nodes {
		switch n.Kind {
		case tmplparse.Text:
			lit(n.Text)
		case tmplparse.Value:
			lit(rd.value(s, n.Ref))
		case tmplparse.Each:
			v, present, _ := rd.resolve(s, n.Ref)
			if !present {
				continue
			}
			var err error
			each(v, func(key, val any, index int) {
				if err != nil {
					return
				}
				inner := withRoot(withRoot(withRoot(s, "key", key), "value", val), "index", float64(index))
				err = rd.render(n.Body, inner, segs)
			})
			if err != nil {
				return err
			}
		case tmplparse.Fill:
			var key strings.Builder
			for _, t := range n.Key {
				if t.IsLit {
					key.WriteString(t.Lit)
				} else {
					key.WriteString(rd.value(s, t.Ref))
				}
			}
			if key.Len() == 0 {
				return fmt.Errorf("a fill key renders empty")
			}
			for _, sg := range *segs {
				if sg.fill && sg.key == key.String() {
					return fmt.Errorf("fill key %q appears twice", key.String())
				}
			}
			*segs = append(*segs, segment{fill: true, key: key.String(), text: rd.text(n.Body, s)})
		}
	}
	return nil
}

// each iterates array elements, or object entries in key order.
func each(v any, fn func(key, val any, index int)) {
	switch c := v.(type) {
	case []any:
		for i, el := range c {
			fn(float64(i), el, i)
		}
	case map[string]any:
		if _, isExpr := c["$expr"]; isExpr {
			return
		}
		keys := make([]string, 0, len(c))
		for k := range c {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return order.Less(keys[i], keys[j]) })
		for i, k := range keys {
			fn(sourceKey(k), c[k], i)
		}
	}
}

// sourceKey undoes the props key escaping ($$x is $x).
func sourceKey(k string) string {
	if strings.HasPrefix(k, "$$") {
		return k[1:]
	}
	return k
}

// format renders a resolved value: strings as-is, $expr
// objects as their source text, arrays joined, other values as
// canonical JSON; then the token's empty fallback and transform.
func format(v any, present bool, t *config.Token) string {
	join := ", "
	if t != nil && t.Join != nil {
		join = *t.Join
	}
	s := ""
	if present {
		s = stringify(v, join)
	}
	if t == nil {
		return s
	}
	if s == "" && t.Empty != nil {
		s = *t.Empty
	}
	switch t.Transform {
	case "slug":
		s = slug(s)
	case "lower":
		s = strings.ToLower(s)
	case "upper":
		s = strings.ToUpper(s)
	}
	return s
}

func stringify(v any, join string) string {
	switch c := v.(type) {
	case nil:
		return ""
	case string:
		return c
	case []any:
		parts := make([]string, len(c))
		for i, el := range c {
			parts[i] = stringify(el, join)
		}
		return strings.Join(parts, join)
	case map[string]any:
		if _, isExpr := c["$expr"]; isExpr {
			text, _ := c["text"].(string)
			return text
		}
	}
	b, err := canon.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// slug lowercases s and turns every run of characters that are not
// letters or digits into one '-', trimming '-' at both ends.
func slug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
			continue
		}
		dash = true
	}
	return b.String()
}

func hasFill(nodes []*tmplparse.Node) bool {
	for _, n := range nodes {
		if n.Kind == tmplparse.Fill || (n.Kind == tmplparse.Each && hasFill(n.Body)) {
			return true
		}
	}
	return false
}

// markerPair renders the fill markers for a key.
type markerPair struct {
	startParts, endParts []string // text between key tags
}

func (m *markerPair) start(key string) string { return strings.Join(m.startParts, key) }
func (m *markerPair) end(key string) string   { return strings.Join(m.endParts, key) }

func (r *genRun) parseMarkers() (*markerPair, error) {
	split := func(name, s string) ([]string, error) {
		if r.shape == nil {
			return nil, r.invalid("fill markers need a token shape")
		}
		var parts []string
		var cur strings.Builder
		for {
			j := strings.Index(s, r.shape.Start)
			if j < 0 {
				cur.WriteString(s)
				break
			}
			cur.WriteString(s[:j])
			rest := s[j+len(r.shape.Start):]
			k := strings.Index(rest, r.shape.End)
			if k < 0 {
				return nil, r.invalid("fill.%s has an unterminated tag", name)
			}
			if tag := strings.TrimSpace(rest[:k]); tag != "key" {
				return nil, r.invalid("fill.%s may only use the key tag, not %q", name, tag)
			}
			parts = append(parts, cur.String())
			cur.Reset()
			s = rest[k+len(r.shape.End):]
		}
		return append(parts, cur.String()), nil
	}
	start, err := split("start", r.g.Fill.Start)
	if err != nil {
		return nil, err
	}
	if len(start) < 2 {
		return nil, r.invalid("fill.start must contain the key tag")
	}
	end, err := split("end", r.g.Fill.End)
	if err != nil {
		return nil, err
	}
	return &markerPair{startParts: start, endParts: end}, nil
}

// extractFills reads the content of every fill region of segs that
// is present in text, keyed by fill key.
func extractFills(text string, segs []segment, m *markerPair) map[string]string {
	out := map[string]string{}
	for _, s := range segs {
		if !s.fill {
			continue
		}
		open := m.start(s.key)
		i := strings.Index(text, open)
		if i < 0 {
			continue
		}
		body := text[i+len(open):]
		j := strings.Index(body, m.end(s.key))
		if j < 0 {
			continue
		}
		out[s.key] = body[:j]
	}
	return out
}

// compose renders the output: generated text, and each fill region
// with its existing content or, for a new region, its default text.
func compose(segs []segment, contents map[string]string, m *markerPair) string {
	var b strings.Builder
	for _, s := range segs {
		if !s.fill {
			b.WriteString(s.text)
			continue
		}
		content, ok := contents[s.key]
		if !ok {
			content = s.text
		}
		b.WriteString(m.start(s.key))
		b.WriteString(content)
		b.WriteString(m.end(s.key))
	}
	return b.String()
}

func normalizeEOL(s string) string {
	return strings.ReplaceAll(s, "\r\n", "\n")
}

// orphanScan finds files that match a generator's output pattern but
// that no subject of any generator renders.
type orphanScan struct {
	run    *genRun
	re     interface{ MatchString(string) bool }
	prefix string
}

var skipDirs = map[string]bool{".git": true, ".backbone": true, "node_modules": true}

func (s orphanScan) find(root string, produced map[string]bool) ([]ir.Result, error) {
	var found []string
	err := gitwalk.Walk(root, s.prefix, skipDirs, func(rel string) error {
		if s.re.MatchString(rel) && !produced[rel] {
			found = append(found, rel)
		}
		return nil
	})
	if err != nil {
		return nil, &diagnostics.ToolError{ID: "backbone/tool/io", Message: fmt.Sprintf("cannot scan %s: %v", s.prefix, err)}
	}
	sort.Strings(found)
	out := make([]ir.Result, 0, len(found))
	for _, rel := range found {
		res := s.run.result(CodeOrphan, fmt.Sprintf("%s matches the output of generator '%s' but no subject renders it.", rel, s.run.g.ID))
		res.File = rel
		out = append(out, res)
	}
	return out, nil
}

func position(src string, off int) (int, int) {
	line := 1 + strings.Count(src[:off], "\n")
	lineStart := strings.LastIndex(src[:off], "\n") + 1
	return line, len([]rune(src[lineStart:off])) + 1
}
