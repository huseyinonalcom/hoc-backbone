// Package selector compiles and matches selectors over nodes and
// declarations of an IR document.
package selector

import (
	"fmt"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/propspath"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/diagnostics"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
)

// Context is where a selector appears; it restricts allowed terms.
type Context int

const (
	CtxNodeSubject Context = iota
	CtxDeclSubject
	CtxCallForm
	CtxGeneratorOrIgnore
	CtxNodeTypeSelect
)

// TermKind discriminates Term.
type TermKind int

const (
	TermStar TermKind = iota
	TermNodeType
	TermProp
	TermRelation
	TermLangPrim
)

// Term is one conjunction member.
type Term struct {
	Kind      TermKind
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
	// TS catalog: interfaces are declarations of category type, and
	// component is a function that returns JSX from a capitalized name.
	tsCategories = map[string]bool{
		"function": true, "class": true, "type": true,
		"const": true, "var": true, "enum": true,
		"import": true, "node": true, "component": true,
		"all": true, "anythingbutfunction": true,
	}
	goCategories = map[string]bool{
		"function": true, "method": true, "init": true, "type": true,
		"interface": true, "const": true, "var": true, "import": true,
		"node": true, "all": true, "anythingbutfunction": true,
	}
	// Dart catalog: no method/component categories (members are not
	// declarations); `all` matches every declaration.
	dartCategories = map[string]bool{
		"function": true, "class": true, "mixin": true, "enum": true,
		"type": true, "extension": true, "const": true, "var": true,
		"import": true, "reexport": true, "directive": true, "node": true,
		"all": true,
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

// Compile parses and validates one selector for ctx.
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
// double-quoted prop-path segment does not separate terms.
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
		return Term{Kind: TermStar}, nil
	case strings.HasPrefix(part, "prop:"):
		rest := part[5:]
		path, value, ok := splitPropTerm(rest)
		if !ok {
			return Term{}, invalidErr("selector %q: prop: term needs path=value", raw)
		}
		segs, err := propspath.Parse(path)
		if err != nil {
			return Term{}, invalidErr("selector %q: bad prop path: %v", raw, err)
		}
		return Term{Kind: TermProp, PropPath: path, PropSegs: segs, PropValue: value}, nil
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
			// subject itself; all terms are allowed except
			// languagePrimitives here, so relation:self matches all and
			// others match nodes related to... themselves (empty). Keep
			// allowed; matching uses the subject as its own reference.
		}
		return Term{Kind: TermRelation, Relation: rel}, nil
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
		return Term{Kind: TermNodeType, Type: part}, nil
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
	t := Term{Kind: TermLangPrim, Lang: lang, Category: cat}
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

// DeclView is a declaration with its file/language for matching.
type DeclView struct {
	Decl       ir.Declaration
	File       string
	Language   string
	BackboneID string // node this declaration is part of ("" if none)
}
