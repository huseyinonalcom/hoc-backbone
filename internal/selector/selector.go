// Package selector compiles and matches §13.4 selectors over nodes and
// declarations of an IR document.
package selector

import (
	"fmt"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/canon"
	"github.com/huseyinonalcom/hoc-backbone/internal/diagnostics"
	"github.com/huseyinonalcom/hoc-backbone/internal/ir"
)

// Context is where a selector appears; it restricts allowed terms (§13.4).
type Context int

const (
	CtxNodeSubject Context = iota
	CtxDeclSubject
	CtxCallForm
	CtxGeneratorOrIgnore
	CtxNodeTypeSelect
)

type termKind int

const (
	termStar termKind = iota
	termNodeType
	termProp
	termRelation
	termLangPrim
)

// Term is one conjunction member.
type Term struct {
	Kind      termKind
	Type      string // nodeType
	PropPath  string
	PropSegs  []any
	PropValue string
	Relation  string
	Lang      string
	Category  string
	Exported  *bool // nil = any
	Member    *bool // nil = any; true = member only, false = toplevel only
}

// Selector is a compiled selector: a conjunction of terms.
type Selector struct {
	Raw   string
	Terms []Term
}

var (
	tsCategories = map[string]bool{
		"function": true, "method": true, "class": true, "type": true,
		"interface": true, "const": true, "var": true, "enum": true,
		"import": true, "node": true, "component": true,
		"all": true, "anythingbutfunction": true,
	}
	goCategories = map[string]bool{
		"function": true, "method": true, "init": true, "type": true,
		"interface": true, "const": true, "var": true, "import": true,
		"node": true, "all": true, "anythingbutfunction": true,
	}
	// Dart catalog (§9.5): no method/node/component categories (members
	// are not declarations); `all` matches every declaration.
	dartCategories = map[string]bool{
		"function": true, "class": true, "mixin": true, "enum": true,
		"type": true, "extension": true, "const": true, "var": true,
		"import": true, "reexport": true, "directive": true, "all": true,
	}
)

// Options carries config knowledge needed for validation.
type Options struct {
	KnownTypes map[string]bool
	HasGroups  bool
}

func invalidErr(format string, args ...any) error {
	return &diagnostics.ToolError{ID: "backbone/config/selector-invalid", Message: fmt.Sprintf(format, args...)}
}

func unknownTypeErr(name string) error {
	return &diagnostics.ToolError{ID: "backbone/config/selector-unknown-type", Message: fmt.Sprintf("unknown node type %q", name)}
}

// Compile parses and validates one selector for ctx (§13.4).
func Compile(raw string, ctx Context, opts Options) (Selector, error) {
	if raw == "" {
		return Selector{}, invalidErr("empty selector")
	}
	sel := Selector{Raw: raw}
	parts := splitTerms(raw)
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return Selector{}, invalidErr("selector %q has an empty term", raw)
		}
		t, err := compileTerm(part, raw, ctx, opts)
		if err != nil {
			return Selector{}, err
		}
		sel.Terms = append(sel.Terms, t)
	}
	return sel, nil
}

// splitTerms splits a selector on top-level "+": a "+" inside a
// double-quoted prop-path segment does not separate terms (§13.4).
func splitTerms(raw string) []string {
	var parts []string
	inStr := false
	start := 0
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if inStr {
			if c == '\\' {
				i++
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '+':
			parts = append(parts, raw[start:i])
			start = i + 1
		}
	}
	return append(parts, raw[start:])
}

func compileTerm(part, raw string, ctx Context, opts Options) (Term, error) {
	switch {
	case part == "*":
		return Term{Kind: termStar}, nil
	case strings.HasPrefix(part, "prop:"):
		rest := part[5:]
		path, value, ok := splitPropTerm(rest)
		if !ok {
			return Term{}, invalidErr("selector %q: prop: term needs path=value", raw)
		}
		segs, err := ir.ParsePropsPath(path)
		if err != nil {
			return Term{}, invalidErr("selector %q: bad prop path: %v", raw, err)
		}
		return Term{Kind: termProp, PropPath: path, PropSegs: segs, PropValue: value}, nil
	case strings.HasPrefix(part, "relation:"):
		rel := part[9:]
		switch rel {
		case "self", "parent", "child", "ancestor", "descendant", "sibling":
		default:
			return Term{}, invalidErr("selector %q: unknown relation %q", raw, rel)
		}
		if ctx != CtxCallForm && ctx != CtxNodeSubject {
			return Term{}, invalidErr("selector %q: relation: is not allowed in this context", raw)
		}
		if ctx == CtxNodeSubject {
			// A node subject selector with relation: is relative to the
			// subject itself; §13.4 allows all terms except
			// languagePrimitives here, so relation:self matches all and
			// others match nodes related to... themselves (empty). Keep
			// allowed; matching uses the subject as its own reference.
		}
		return Term{Kind: termRelation, Relation: rel}, nil
	case strings.HasPrefix(part, "languagePrimitives."):
		if ctx == CtxNodeSubject {
			return Term{}, invalidErr("selector %q: languagePrimitives. is not allowed in node subjects", raw)
		}
		return compileLangPrim(part, raw, ctx)
	default:
		// Node type name.
		if !isNodeTypeShape(part) {
			return Term{}, invalidErr("selector %q: malformed term %q", raw, part)
		}
		if ctx == CtxNodeTypeSelect {
			return Term{}, invalidErr("selector %q: only languagePrimitives. terms are allowed in node type select", raw)
		}
		if len(opts.KnownTypes) > 0 && !opts.KnownTypes[part] {
			return Term{}, unknownTypeErr(part)
		}
		return Term{Kind: termNodeType, Type: part}, nil
	}
}

func isNodeTypeShape(s string) bool {
	if s == "" || s[0] < 'A' || s[0] > 'Z' {
		return false
	}
	for _, r := range s {
		if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

func splitPropTerm(rest string) (path, value string, ok bool) {
	depth := 0
	inStr := false
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		if inStr {
			if c == '\\' {
				i++
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '[':
			depth++
		case ']':
			depth--
		case '=':
			if depth == 0 {
				return rest[:i], rest[i+1:], true
			}
		}
	}
	return "", "", false
}

func compileLangPrim(part, raw string, ctx Context) (Term, error) {
	rest := strings.TrimPrefix(part, "languagePrimitives.")
	segs := strings.Split(rest, ".")
	if len(segs) < 2 {
		return Term{}, invalidErr("selector %q: malformed languagePrimitives term", raw)
	}
	lang := segs[0]
	cat := segs[1]
	if lang != "ts" && lang != "go" && lang != "dart" {
		return Term{}, invalidErr("selector %q: unknown language %q", raw, lang)
	}
	cats := tsCategories
	if lang == "go" {
		cats = goCategories
	}
	if lang == "dart" {
		cats = dartCategories
	}
	if !cats[cat] {
		return Term{}, invalidErr("selector %q: unknown %s category %q", raw, lang, cat)
	}
	if ctx == CtxNodeTypeSelect && cat == "all" {
		return Term{}, invalidErr("selector %q: pseudo-category all is not allowed in node type select", raw)
	}
	t := Term{Kind: termLangPrim, Lang: lang, Category: cat}
	mods := segs[2:]
	seenExport, seenPlace := false, false
	for _, m := range mods {
		switch m {
		case "exported", "unexported":
			if seenExport {
				return Term{}, invalidErr("selector %q: duplicate export modifier", raw)
			}
			if seenPlace {
				return Term{}, invalidErr("selector %q: export modifier must come first", raw)
			}
			seenExport = true
			v := m == "exported"
			t.Exported = &v
		case "member", "toplevel":
			if seenPlace {
				return Term{}, invalidErr("selector %q: duplicate placement modifier", raw)
			}
			seenPlace = true
			if cat != "function" && cat != "component" && cat != "all" {
				return Term{}, invalidErr("selector %q: member/toplevel only allowed with function, component or all", raw)
			}
			v := m == "member"
			t.Member = &v
		default:
			return Term{}, invalidErr("selector %q: unknown modifier %q", raw, m)
		}
	}
	return t, nil
}

// Matcher indexes an IR document for selector matching.
type Matcher struct {
	nodes    map[string]*ir.Node
	nodeDecl map[string]*declInfo // node id -> its declaration
	declNode map[string]string    // decl id -> node id
	declFile map[string]string    // decl id -> file path
	parents  map[string][]string
	children map[string][]string
	declByID map[string]*declInfo
	fileOf   map[string]string // node id -> file
	language map[string]string // file path -> language
}

type declInfo struct {
	decl ir.Declaration
	file string
	lang string
}

// NewMatcher builds a Matcher over doc.
func NewMatcher(doc *ir.IR) *Matcher {
	m := &Matcher{
		nodes:    map[string]*ir.Node{},
		nodeDecl: map[string]*declInfo{},
		declNode: map[string]string{},
		declFile: map[string]string{},
		parents:  map[string][]string{},
		children: map[string][]string{},
		declByID: map[string]*declInfo{},
		fileOf:   map[string]string{},
		language: map[string]string{},
	}
	for i := range doc.Files {
		f := &doc.Files[i]
		m.language[f.Path] = f.Language
		for _, d := range f.Declarations {
			di := &declInfo{decl: d, file: f.Path, lang: f.Language}
			m.declByID[d.ID] = di
			m.declFile[d.ID] = f.Path
			if d.BackboneID != "" {
				m.declNode[d.ID] = d.BackboneID
			}
		}
	}
	for i := range doc.Nodes {
		n := &doc.Nodes[i]
		m.nodes[n.BackboneID] = n
		m.fileOf[n.BackboneID] = n.File
		// Top-level nodes carry their declaration id as backbone-id
		// (§8.5); nested nodes have no declaration. Prefer the
		// declaration whose BackboneID names this node (the one the
		// node represents); fall back to the id lookup.
		if di, ok := m.declByID[n.BackboneID]; ok {
			m.nodeDecl[n.BackboneID] = di
		}
	}
	for _, di := range m.declByID {
		if di.decl.BackboneID != "" {
			if _, exists := m.nodeDecl[di.decl.BackboneID]; !exists {
				m.nodeDecl[di.decl.BackboneID] = di
			}
		}
	}
	for _, e := range doc.Edges {
		if e.Kind == "contains" && !e.Derived.Unresolved {
			m.parents[e.To] = append(m.parents[e.To], e.From)
			m.children[e.From] = append(m.children[e.From], e.To)
		}
	}
	return m
}

// MatchEdgeTarget matches a selector against an edge's target id.
// An unresolved target (§10.6) is not a node and matches nothing.
func (m *Matcher) MatchEdgeTarget(sel Selector, to, subjectID string) bool {
	if _, ok := m.nodes[to]; ok {
		return m.MatchNode(sel, to, subjectID)
	}
	return false
}

// Node returns the node with id, or nil.
func (m *Matcher) Node(id string) *ir.Node { return m.nodes[id] }

// DeclView is a declaration with its file/language for matching.
type DeclView struct {
	Decl       ir.Declaration
	File       string
	Language   string
	BackboneID string // node this declaration is part of ("" if none)
}

// Decl looks up a declaration by id.
func (m *Matcher) Decl(id string) (DeclView, bool) {
	di, ok := m.declByID[id]
	if !ok {
		return DeclView{}, false
	}
	return DeclView{Decl: di.decl, File: di.file, Language: di.lang, BackboneID: m.declNode[id]}, true
}

// MatchNode reports whether sel matches the node. subjectID is the rule
// subject for relation: terms ("" when unavailable).
func (m *Matcher) MatchNode(sel Selector, nodeID, subjectID string) bool {
	n := m.nodes[nodeID]
	if n == nil {
		return false
	}
	for _, t := range sel.Terms {
		if !m.matchNodeTerm(t, n, subjectID) {
			return false
		}
	}
	return true
}

func (m *Matcher) matchNodeTerm(t Term, n *ir.Node, subjectID string) bool {
	switch t.Kind {
	case termStar:
		return true
	case termNodeType:
		return n.Type == t.Type
	case termProp:
		v, ok := ir.GetPath(n.Props, t.PropSegs)
		if !ok {
			return false
		}
		return scalarEquals(v, t.PropValue)
	case termRelation:
		return m.matchRelation(t.Relation, n.BackboneID, subjectID, n)
	case termLangPrim:
		di := m.nodeDecl[n.BackboneID]
		if di == nil {
			return false
		}
		return m.matchLangPrim(t, di.decl, di.lang)
	}
	return false
}

// MatchDecl reports whether sel matches a declaration. Node terms
// evaluate on its node (§13.4). subjectID is only used by call-form
// contexts when the declaration subject is a node declaration.
func (m *Matcher) MatchDecl(sel Selector, dv DeclView, subjectID string) bool {
	for _, t := range sel.Terms {
		if !m.matchDeclTerm(t, dv, subjectID) {
			return false
		}
	}
	return true
}

func (m *Matcher) matchDeclTerm(t Term, dv DeclView, subjectID string) bool {
	switch t.Kind {
	case termStar:
		return true
	case termLangPrim:
		return m.matchLangPrim(t, dv.Decl, dv.Language)
	}
	// Node terms evaluate on the node this declaration is part of.
	if dv.BackboneID == "" {
		return false
	}
	n := m.nodes[dv.BackboneID]
	if n == nil {
		return false
	}
	if subjectID == "" {
		subjectID = dv.BackboneID
	}
	return m.matchNodeTerm(t, n, subjectID)
}

func (m *Matcher) matchLangPrim(t Term, d ir.Declaration, lang string) bool {
	if t.Lang != lang {
		return false
	}
	switch t.Category {
	case "all":
		// matches every declaration
	case "anythingbutfunction":
		// §7.3 (ts): every category except function. §7.4 (go):
		// except function and method.
		if d.Primitive == "function" || (lang == "go" && d.Primitive == "method") {
			return false
		}
	default:
		if d.Primitive != t.Category {
			return false
		}
	}
	if t.Exported != nil && d.Exported != *t.Exported {
		return false
	}
	if t.Member != nil && d.Member != *t.Member {
		return false
	}
	return true
}

func (m *Matcher) matchRelation(rel, nodeID, subjectID string, n *ir.Node) bool {
	if subjectID == "" {
		subjectID = nodeID
	}
	// Relations are relative to the subject (§13.4): relation:X matches
	// nodeID when nodeID stands in relation X to the subject — "parent"
	// is the subject's parent, "owner" the subject's owner, and so on.
	switch rel {
	case "self":
		return nodeID == subjectID
	case "parent":
		return containsStr(m.parents[subjectID], nodeID)
	case "child":
		return containsStr(m.parents[nodeID], subjectID)
	case "ancestor":
		// node is an ancestor of the subject (via composes, any chain).
		return m.reaches(nodeID, subjectID, m.children)
	case "descendant":
		return m.reaches(subjectID, nodeID, m.children)
	case "sibling":
		if nodeID == subjectID {
			return false
		}
		for _, p := range m.parents[nodeID] {
			if containsStr(m.parents[subjectID], p) {
				return true
			}
		}
		return false
	}
	return false
}

func (m *Matcher) reaches(from, to string, children map[string][]string) bool {
	seen := map[string]bool{from: true}
	stack := []string{from}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, ch := range children[cur] {
			if ch == to {
				return true
			}
			if !seen[ch] {
				seen[ch] = true
				stack = append(stack, ch)
			}
		}
	}
	return false
}

func containsStr(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// scalarEquals implements §13.4 prop: matching: a string value
// compares verbatim; numbers, booleans and null compare by their
// canonical JSON (§11.2) against the scalar text.
func scalarEquals(v any, text string) bool {
	if t, ok := v.(string); ok {
		return t == text
	}
	b, err := canon.Marshal(v)
	return err == nil && string(b) == text
}
