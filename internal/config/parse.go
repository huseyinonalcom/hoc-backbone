package config

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// Parser for the §4.2 static subset. Not a general TypeScript parser:
// constructs outside the subset fail with backbone/config/not-static (or
// backbone/config/syntax-error for malformed input). See evaluate.go.

type parser struct {
	ev   *evaluator
	mod  *evalModule
	file string // display path for errors
	dir  string // directory of the module file, for relative resolution
	toks []token
	pos  int
	// binding is the top-level binding currently being evaluated
	// ("default", a const name); literals created under it take its
	// source identity (§5.5).
	binding string
}

// registerLiteral records the source identity of a freshly created
// literal under the binding being evaluated, when there is one,
// plus the literal's start position for later error reporting.
// The first registration wins: a literal spread into another
// object keeps the position of the literal that defined it.
func (p *parser) registerLiteral(v any, start token) {
	if p.binding != "" {
		p.ev.registerIdentity(v, p.mod.info.Source+"#"+p.binding)
	}
	if k := identityKey(v); k != 0 {
		if _, ok := p.ev.positions[k]; !ok {
			p.ev.positions[k] = SrcPos{File: p.file, Line: start.line, Col: start.col}
		}
	}
}

// collectMissing records a failed property access or unbound name
// and yields the sentinel so evaluation continues and reports
// every missing reference in one pass.
func (p *parser) collectMissing(tok token, what string) any {
	p.ev.missing = append(p.ev.missing, &evalError{
		id: "backbone/config/not-static",
		msg: what + " is not statically evaluable (§4.2)",
		file: p.file, line: tok.line, col: tok.col,
	})
	return missingSentinel
}

// evalFile evaluates one config module with the kernel's own
// parser (§4.2). Config parsing is kernel business: no adapter is
// involved in evaluating backbone.config.mts.
func (ev *evaluator) evalFile(m *evalModule, raw []byte, display string) error {
	toks, err := lexAll(string(raw))
	if err != nil {
		if le, ok := err.(*lexError); ok {
			return &evalError{id: "backbone/config/syntax-error", msg: le.msg, file: display, line: le.line, col: le.col}
		}
		return err
	}
	p := &parser{ev: ev, mod: m, file: display, dir: filepath.Dir(m.info.Path), toks: toks}
	m.exports = map[string]any{}
	for p.peek().kind != tEOF {
		if err := p.statement(); err != nil {
			return err
		}
	}
	return nil
}

func (p *parser) peek() token { return p.toks[p.pos] }
func (p *parser) next() token { t := p.toks[p.pos]; p.pos++; return t }
func (p *parser) atEOF() bool { return p.peek().kind == tEOF }
func (p *parser) semi() {
	if p.peek().isPunct(";") {
		p.next()
	}
}

func (p *parser) syntaxErr(tok token, msg string) error {
	return &evalError{id: "backbone/config/syntax-error", msg: msg, file: p.file, line: tok.line, col: tok.col}
}

func (p *parser) notStatic(tok token, what string) error {
	return &evalError{id: "backbone/config/not-static", msg: what + " is not statically evaluable (§4.2)", file: p.file, line: tok.line, col: tok.col}
}

func (p *parser) expectPunct(s string) (token, error) {
	t := p.next()
	if !t.isPunct(s) {
		return t, p.syntaxErr(t, "expected "+strconv.Quote(s))
	}
	return t, nil
}

func (p *parser) expectIdent() (token, error) {
	t := p.next()
	if t.kind != tIdent {
		return t, p.syntaxErr(t, "expected identifier")
	}
	return t, nil
}

func (p *parser) statement() error {
	t := p.peek()
	if t.isPunct(";") {
		p.next()
		return nil
	}
	if t.kind != tIdent {
		return p.notStatic(t, "statement starting with "+describeTok(t))
	}
	switch t.text {
	case "import":
		return p.importStmt()
	case "export":
		return p.exportStmt()
	case "const":
		p.next()
		_, err := p.constDecls(false)
		return err
	case "let", "var":
		return p.notStatic(t, t.text+" declarations")
	default:
		return p.notStatic(t, "statement")
	}
}

func describeTok(t token) string {
	if t.kind == tPunct || t.kind == tIdent {
		return strconv.Quote(t.text)
	}
	return "token"
}

func (p *parser) importStmt() error {
	start := p.next() // import
	// import type ... from "..." — ignored (§4.2).
	if p.peek().isIdent("type") {
		// Distinguish `import type ...` (type-only) from a default binding
		// literally named "type": type-only has {, *, or an identifier
		// followed by `from` or `,`.
		p.next()
		p.skipToStringOrSemi()
		return nil
	}
	if p.peek().kind == tString {
		return p.notStatic(start, "side-effect imports")
	}
	type binding struct{ local, imported string }
	var binds []binding
	if p.peek().isPunct("*") {
		return p.notStatic(p.peek(), "namespace imports")
	}
	if p.peek().kind == tIdent {
		name := p.next()
		binds = append(binds, binding{name.text, "default"})
		if p.peek().isPunct(",") {
			p.next()
		}
	}
	if p.peek().isPunct("{") {
		p.next()
		for !p.peek().isPunct("}") {
			if p.atEOF() {
				return p.syntaxErr(p.peek(), "unterminated import list")
			}
			typeOnly := false
			if p.peek().isIdent("type") {
				p.next() // per-entry type qualifier
				typeOnly = true
				if p.peek().isPunct(",") || p.peek().isPunct("}") {
					continue
				}
			}
			first, err := p.expectIdent()
			if err != nil {
				return err
			}
			local := first.text
			if p.peek().isIdent("as") {
				p.next()
				alias, err := p.expectIdent()
				if err != nil {
					return err
				}
				local = alias.text
			}
			if !typeOnly {
				binds = append(binds, binding{local, first.text})
			}
			if p.peek().isPunct(",") {
				p.next()
			} else {
				break
			}
		}
		if _, err := p.expectPunct("}"); err != nil {
			return err
		}
	}
	if !p.peek().isIdent("from") {
		return p.syntaxErr(p.peek(), "expected \"from\" in import")
	}
	p.next()
	specTok := p.next()
	if specTok.kind != tString && specTok.kind != tTemplate {
		return p.syntaxErr(specTok, "expected module specifier string")
	}
	p.semi()
	target, err := p.ev.resolveSpecifier(specTok.str, p.dir)
	if err != nil {
		return err
	}
	for _, b := range binds {
		v, ok := target.exports[b.imported]
		if !ok {
			return &evalError{id: "backbone/config/invalid", msg: fmt.Sprintf("module %s has no export %q", target.info.Source, b.imported), file: p.file, line: start.line, col: start.col}
		}
		p.mod.bindings[b.local] = v
	}
	return nil
}

// skipToStringOrSemi consumes an import-type remainder: tokens up to and
// including the specifier string (then an optional semicolon), or a bare
// semicolon.
func (p *parser) skipToStringOrSemi() {
	for !p.atEOF() {
		t := p.next()
		if t.kind == tString || t.kind == tTemplate {
			p.semi()
			return
		}
		if t.isPunct(";") {
			return
		}
	}
}

func (p *parser) exportStmt() error {
	start := p.next() // export
	t := p.peek()
	switch {
	case t.isIdent("default"):
		p.next()
		if _, dup := p.mod.exports["default"]; dup {
			return p.notStatic(start, "a second default export")
		}
		p.binding = "default"
		v, err := p.expr()
		p.binding = ""
		if err != nil {
			return err
		}
		p.mod.exports["default"] = v
		p.ev.registerIdentity(v, p.mod.info.Source+"#default")
		p.semi()
		return nil
	case t.isIdent("const"):
		p.next()
		_, err := p.constDecls(true)
		return err
	case t.isIdent("type"):
		p.next()
		p.skipType(map[string]bool{";": true}, map[string]bool{"export": true, "import": true, "const": true})
		p.semi()
		return nil
	case t.isPunct("{"):
		return p.exportList(start)
	default:
		return p.notStatic(t, "export form")
	}
}

func (p *parser) exportList(start token) error {
	p.next() // {
	type pair struct{ local, exported string }
	var pairs []pair
	for !p.peek().isPunct("}") {
		if p.atEOF() {
			return p.syntaxErr(p.peek(), "unterminated export list")
		}
		if p.peek().isIdent("type") {
			p.next() // per-entry type qualifier (skipped binding below still names a type; exports entry only if value exists)
		}
		first, err := p.expectIdent()
		if err != nil {
			return err
		}
		exported := first.text
		if p.peek().isIdent("as") {
			p.next()
			alias, err := p.expectIdent()
			if err != nil {
				return err
			}
			exported = alias.text
		}
		pairs = append(pairs, pair{first.text, exported})
		if p.peek().isPunct(",") {
			p.next()
		} else {
			break
		}
	}
	if _, err := p.expectPunct("}"); err != nil {
		return err
	}
	if p.peek().isIdent("from") {
		p.next()
		specTok := p.next()
		if specTok.kind != tString && specTok.kind != tTemplate {
			return p.syntaxErr(specTok, "expected module specifier string")
		}
		p.semi()
		target, err := p.ev.resolveSpecifier(specTok.str, p.dir)
		if err != nil {
			return err
		}
		for _, pr := range pairs {
			v, ok := target.exports[pr.local]
			if !ok {
				return &evalError{id: "backbone/config/invalid", msg: fmt.Sprintf("module %s has no export %q", target.info.Source, pr.local), file: p.file, line: start.line, col: start.col}
			}
			p.mod.exports[pr.exported] = v
		}
		return nil
	}
	p.semi()
	for _, pr := range pairs {
		v, ok := p.mod.bindings[pr.local]
		if !ok {
			return p.notStatic(start, "export of unbound name "+strconv.Quote(pr.local))
		}
		p.mod.exports[pr.exported] = v
		p.ev.registerIdentity(v, p.mod.info.Source+"#"+pr.exported)
	}
	return nil
}

func (p *parser) constDecls(exported bool) ([]string, error) {
	var names []string
	for {
		nameTok, err := p.expectIdent()
		if err != nil {
			return names, err
		}
		if p.peek().isPunct(":") {
			p.next()
			p.skipType(map[string]bool{"=": true}, nil)
		} else if p.peek().isPunct(",") || p.peek().isPunct(";") || p.atEOF() {
			return names, p.notStatic(nameTok, "const without initializer")
		}
		if _, err := p.expectPunct("="); err != nil {
			return names, err
		}
		prevBinding := p.binding
		p.binding = nameTok.text
		v, err := p.expr()
		p.binding = prevBinding
		if err != nil {
			return names, err
		}
		p.mod.bindings[nameTok.text] = v
		if exported {
			p.mod.exports[nameTok.text] = v
			p.ev.registerIdentity(v, p.mod.info.Source+"#"+nameTok.text)
		} else {
			p.ev.registerIdentity(v, p.mod.info.Source+"#"+nameTok.text)
		}
		names = append(names, nameTok.text)
		if p.peek().isPunct(",") {
			p.next()
			continue
		}
		break
	}
	p.semi()
	return names, nil
}

// skipType consumes a type expression (for annotations, `as`, `satisfies`,
// and angle casts) up to a depth-0 stop punct or stop identifier.
func (p *parser) skipType(stopPunct, stopIdent map[string]bool) {
	angle, paren, bracket, brace := 0, 0, 0, 0
	for !p.atEOF() {
		t := p.peek()
		atTop := angle == 0 && paren == 0 && bracket == 0 && brace == 0
		if atTop {
			if t.kind == tPunct && stopPunct[t.text] {
				return
			}
			if t.kind == tIdent && stopIdent[t.text] {
				return
			}
		}
		p.next()
		if t.kind != tPunct {
			continue
		}
		switch t.text {
		case "<":
			angle++
		case ">":
			if angle > 0 {
				angle--
			}
		case "(":
			paren++
		case ")":
			if paren > 0 {
				paren--
			}
		case "[":
			bracket++
		case "]":
			if bracket > 0 {
				bracket--
			}
		case "{":
			brace++
		case "}":
			if brace > 0 {
				brace--
			}
		}
	}
}

var binaryPuncts = map[string]bool{
	"+": true, "*": true, "/": true, "%": true, "&&": true, "||": true,
	"??": true, "==": true, "===": true, "!=": true, "!==": true,
	"<": true, ">": true, "<=": true, ">=": true, "&": true, "|": true,
	"^": true, "**": true,
}

// expr evaluates one §4.2 expression.
func (p *parser) expr() (any, error) {
	// Angle-bracket assertion <T>expr.
	if p.peek().isPunct("<") {
		p.next()
		p.skipType(map[string]bool{">": true}, nil)
		if _, err := p.expectPunct(">"); err != nil {
			return nil, err
		}
	}
	if p.peek().isPunct("-") {
		minus := p.next()
		t := p.peek()
		if t.kind != tNumber {
			return nil, p.notStatic(minus, "unary minus on a non-number")
		}
		p.next()
		n, err := parseConfigNumber(t, p)
		if err != nil {
			return nil, err
		}
		return p.postfix(-n)
	}
	v, err := p.primary()
	if err != nil {
		return nil, err
	}
	return p.postfix(v)
}

func parseConfigNumber(t token, p *parser) (float64, error) {
	if t.bigint {
		return 0, p.notStatic(t, "BigInt literals")
	}
	n, ok := numberFromText(t.text)
	if !ok {
		return 0, p.syntaxErr(t, "invalid number literal")
	}
	return n, nil
}

// numberFromText parses one JS numeric literal text (underscores and
// 0x hex accepted; anything strconv rejects reports false).
func numberFromText(text string) (float64, bool) {
	text = strings.ReplaceAll(text, "_", "")
	if strings.HasPrefix(text, "0x") || strings.HasPrefix(text, "0X") {
		n, err := strconv.ParseInt(text[2:], 16, 64)
		if err != nil {
			return 0, false
		}
		return float64(n), true
	}
	n, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

// postfix applies member access, non-null !, and as/satisfies wrappers.
func (p *parser) postfix(v any) (any, error) {
	for {
		t := p.peek()
		switch {
		case t.isPunct("."):
			p.next()
			keyTok, err := p.expectIdent()
			if err != nil {
				return nil, err
			}
			next, ok := memberValue(v, keyTok.text)
			if !ok {
				v = p.collectMissing(keyTok, "property access on a non-object or missing key")
				continue
			}
			v = next
		case t.isPunct("["):
			p.next()
			keyTok := p.next()
			var key string
			switch keyTok.kind {
			case tString, tTemplate:
				key = keyTok.str
			case tNumber:
				n, err := parseConfigNumber(keyTok, p)
				if err != nil {
					return nil, err
				}
				key = formatNumberKey(n)
			default:
				return nil, p.notStatic(keyTok, "computed property access")
			}
			if _, err := p.expectPunct("]"); err != nil {
				return nil, err
			}
			next, ok := memberValue(v, key)
			if !ok {
				v = p.collectMissing(keyTok, "property access on a non-object or missing key")
				continue
			}
			v = next
		case t.isPunct("!"):
			p.next() // non-null assertion, stripped (§4.2)
		case t.isIdent("as"), t.isIdent("satisfies"):
			p.next()
			p.skipType(map[string]bool{",": true, ")": true, "]": true, "}": true, ";": true}, nil)
		case t.isPunct("("):
			return nil, p.notStatic(t, "call expressions")
		case t.isPunct("?."):
			return nil, p.notStatic(t, "optional chaining")
		case t.isPunct("?"):
			return nil, p.notStatic(t, "conditional expressions")
		case t.kind == tPunct && binaryPuncts[t.text]:
			return nil, p.notStatic(t, "binary operators")
		default:
			return v, nil
		}
	}
}

func memberValue(v any, key string) (any, bool) {
	if _, isMissing := v.(missingVal); isMissing {
		// Already reported at the access that produced the
		// sentinel; further accesses stay silent.
		return missingSentinel, true
	}
	switch c := v.(type) {
	case map[string]any:
		r, ok := c[key]
		return r, ok
	case []any:
		n, err := strconv.Atoi(key)
		if err != nil || n < 0 || n >= len(c) {
			return nil, false
		}
		return c[n], true
	}
	return nil, false
}

func formatNumberKey(n float64) string {
	if n == float64(int64(n)) {
		return strconv.FormatInt(int64(n), 10)
	}
	return strconv.FormatFloat(n, 'g', -1, 64)
}

func (p *parser) primary() (any, error) {
	t := p.next()
	switch t.kind {
	case tString:
		return t.str, nil
	case tTemplate:
		return t.str, nil
	case tTemplateSub:
		return nil, p.notStatic(t, "template literals with substitutions")
	case tNumber:
		return parseConfigNumber(t, p)
	case tPunct:
		switch t.text {
		case "(":
			v, err := p.expr()
			if err != nil {
				return nil, err
			}
			if _, err := p.expectPunct(")"); err != nil {
				return nil, err
			}
			return v, nil
		case "[":
			return p.arrayLiteral(t)
		case "{":
			return p.objectLiteral(t)
		}
		return nil, p.notStatic(t, "expression starting with "+strconv.Quote(t.text))
	case tIdent:
		switch t.text {
		case "true":
			return true, nil
		case "false":
			return false, nil
		case "null":
			return nil, nil
		case "undefined":
			return nil, p.notStatic(t, "undefined")
		}
		v, ok := p.mod.bindings[t.text]
		if !ok {
			return p.collectMissing(t, "reference to unbound name "+strconv.Quote(t.text)), nil
		}
		return v, nil
	}
	return nil, p.syntaxErr(t, "unexpected end of file in expression")
}

func (p *parser) arrayLiteral(start token) (any, error) {
	out := []any{}
	p.registerLiteral(out, start)
	if p.peek().isPunct("]") {
		p.next()
		return out, nil
	}
	for {
		if p.peek().isPunct("...") {
			spread := p.next()
			v, err := p.expr()
			if err != nil {
				return nil, err
			}
			if _, isMissing := v.(missingVal); !isMissing {
				arr, ok := v.([]any)
				if !ok {
					return nil, p.notStatic(spread, "spread of a non-array")
				}
				out = append(out, arr...)
			}
		} else if p.peek().isPunct(",") {
			return nil, p.notStatic(p.peek(), "array holes")
		} else {
			v, err := p.expr()
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		if p.peek().isPunct(",") {
			p.next()
			if p.peek().isPunct("]") {
				p.next()
				return out, nil
			}
			continue
		}
		if _, err := p.expectPunct("]"); err != nil {
			return nil, err
		}
		return out, nil
	}
}

func (p *parser) objectLiteral(start token) (any, error) {
	out := map[string]any{}
	p.registerLiteral(out, start)
	if p.peek().isPunct("}") {
		p.next()
		p.ev.registerOrder(out, nil)
		return out, nil
	}
	var keys []string
	seenKey := map[string]bool{}
	noteKey := func(k string) {
		if !seenKey[k] {
			seenKey[k] = true
			keys = append(keys, k)
		}
	}
	for {
		if p.peek().isPunct("...") {
			spread := p.next()
			v, err := p.expr()
			if err != nil {
				return nil, err
			}
			if _, isMissing := v.(missingVal); !isMissing {
				obj, ok := v.(map[string]any)
				if !ok {
					return nil, p.notStatic(spread, "spread of a non-object")
				}
				for _, k := range p.ev.orderOf(obj) {
					noteKey(k)
				}
				for k, val := range obj {
					noteKey(k)
					out[k] = val
				}
			}
		} else {
			keyTok := p.next()
			var key string
			switch keyTok.kind {
			case tIdent:
				key = keyTok.text
			case tString, tTemplate:
				key = keyTok.str
			case tNumber:
				n, err := parseConfigNumber(keyTok, p)
				if err != nil {
					return nil, err
				}
				key = formatNumberKey(n)
			case tPunct:
				if keyTok.text == "[" {
					return nil, p.notStatic(keyTok, "computed keys")
				}
				return nil, p.syntaxErr(keyTok, "expected object key")
			default:
				return nil, p.syntaxErr(keyTok, "expected object key")
			}
			// Method/getter/setter definitions are not-static (§4.2).
			if keyTok.kind == tIdent && (key == "get" || key == "set") &&
				(p.peek().kind == tIdent || p.peek().kind == tString || p.peek().isPunct("[")) {
				return nil, p.notStatic(keyTok, "getter/setter definitions")
			}
			if p.peek().isPunct("(") {
				return nil, p.notStatic(keyTok, "method definitions")
			}
			if p.peek().isPunct(":") {
				p.next()
				v, err := p.expr()
				if err != nil {
					return nil, err
				}
				noteKey(key)
				out[key] = v
			} else {
				// Shorthand { a }.
				if keyTok.kind != tIdent {
					return nil, p.syntaxErr(keyTok, "expected \":\" after object key")
				}
				v, ok := p.mod.bindings[key]
				if !ok {
					return nil, p.notStatic(keyTok, "shorthand of unbound name "+strconv.Quote(key))
				}
				noteKey(key)
				out[key] = v
			}
		}
		if p.peek().isPunct(",") {
			p.next()
			if p.peek().isPunct("}") {
				p.next()
				p.ev.registerOrder(out, keys)
				return out, nil
			}
			continue
		}
		if _, err := p.expectPunct("}"); err != nil {
			return nil, err
		}
		p.ev.registerOrder(out, keys)
		return out, nil
	}
}
