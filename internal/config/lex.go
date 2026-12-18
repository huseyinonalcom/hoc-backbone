package config

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Token kinds for the §4.2 static-evaluation subset lexer. The full
// TypeScript grammar is the TS adapter's job (§6.5 parse); this lexer only
// needs to tokenize the constructs §4.2 allows and to reject the rest with
// the right error id.
type tokKind int

const (
	tEOF tokKind = iota
	tIdent
	tString
	tNumber
	tTemplate // template literal without substitutions (value in str)
	tTemplateSub
	tPunct
)

type token struct {
	kind   tokKind
	text   string // ident, punct, or raw number text
	str    string // decoded string/template value
	bigint bool   // number token had an n suffix
	line   int
	col    int
}

func (t token) isPunct(s string) bool { return t.kind == tPunct && t.text == s }
func (t token) isIdent(s string) bool { return t.kind == tIdent && t.text == s }

type lexError struct {
	msg       string
	line, col int
}

func (e *lexError) Error() string { return e.msg }

type lexer struct {
	src  string
	pos  int // byte offset
	line int
	col  int // code points, 1-based
}

func lexAll(src string) ([]token, error) {
	lx := &lexer{src: src, line: 1, col: 1}
	var toks []token
	for {
		tok, err := lx.next()
		if err != nil {
			return nil, err
		}
		toks = append(toks, tok)
		if tok.kind == tEOF {
			return toks, nil
		}
	}
}

func (lx *lexer) errAt(msg string) error {
	return &lexError{msg: msg, line: lx.line, col: lx.col}
}

func (lx *lexer) peekByte() byte {
	if lx.pos >= len(lx.src) {
		return 0
	}
	return lx.src[lx.pos]
}

func (lx *lexer) advance() rune {
	if lx.pos >= len(lx.src) {
		return 0
	}
	r, size := utf8.DecodeRuneInString(lx.src[lx.pos:])
	lx.pos += size
	if r == '\n' {
		lx.line++
		lx.col = 1
	} else {
		lx.col++
	}
	return r
}

func (lx *lexer) skipSpaceAndComments() error {
	for lx.pos < len(lx.src) {
		c := lx.src[lx.pos]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\v' || c == '\f':
			lx.advance()
		case c == '/' && lx.pos+1 < len(lx.src) && lx.src[lx.pos+1] == '/':
			for lx.pos < len(lx.src) && lx.src[lx.pos] != '\n' {
				lx.advance()
			}
		case c == '/' && lx.pos+1 < len(lx.src) && lx.src[lx.pos+1] == '*':
			lx.advance()
			lx.advance()
			closed := false
			for lx.pos < len(lx.src) {
				if lx.src[lx.pos] == '*' && lx.pos+1 < len(lx.src) && lx.src[lx.pos+1] == '/' {
					lx.advance()
					lx.advance()
					closed = true
					break
				}
				lx.advance()
			}
			if !closed {
				return lx.errAt("unterminated block comment")
			}
		default:
			return nil
		}
	}
	return nil
}

var multiPuncts = []string{
	"...", "===", "!==", "=>", "?.", "??", "==", "!=", "<=", ">=",
	"&&", "||", "++", "--", "+=", "-=", "*=", "/=", "**",
}

func (lx *lexer) next() (token, error) {
	if err := lx.skipSpaceAndComments(); err != nil {
		return token{}, err
	}
	line, col := lx.line, lx.col
	if lx.pos >= len(lx.src) {
		return token{kind: tEOF, line: line, col: col}, nil
	}
	c := lx.src[lx.pos]
	switch {
	case isIdentStart(rune(c)):
		start := lx.pos
		for lx.pos < len(lx.src) && isIdentPart(rune(lx.src[lx.pos])) {
			// Identifiers are ASCII in configs; consume runes wholesale.
			lx.advance()
			if lx.pos < len(lx.src) && lx.src[lx.pos] >= 0x80 {
				for lx.pos < len(lx.src) && lx.src[lx.pos] >= 0x80 {
					lx.advance()
				}
			}
		}
		return token{kind: tIdent, text: lx.src[start:lx.pos], line: line, col: col}, nil
	case c >= '0' && c <= '9':
		return lx.lexNumber(line, col)
	case c == '"' || c == '\'':
		return lx.lexString(line, col)
	case c == '`':
		return lx.lexTemplate(line, col)
	}
	for _, p := range multiPuncts {
		if strings.HasPrefix(lx.src[lx.pos:], p) {
			for range p {
				lx.advance()
			}
			return token{kind: tPunct, text: p, line: line, col: col}, nil
		}
	}
	lx.advance()
	if c >= 0x80 {
		return token{}, &lexError{msg: fmt.Sprintf("unexpected character %q", rune(c)), line: line, col: col}
	}
	return token{kind: tPunct, text: string(c), line: line, col: col}, nil
}

func isIdentStart(r rune) bool {
	return r == '_' || r == '$' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

func isIdentPart(r rune) bool {
	return isIdentStart(r) || (r >= '0' && r <= '9')
}

func (lx *lexer) lexNumber(line, col int) (token, error) {
	start := lx.pos
	for lx.pos < len(lx.src) {
		c := lx.src[lx.pos]
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' || c == '.' {
			// A lone '.' ends the number only when not part of a float;
			// "1.toString" is a call form and will be not-static later.
			if c == '.' && lx.pos+1 < len(lx.src) && !(lx.src[lx.pos+1] >= '0' && lx.src[lx.pos+1] <= '9') && start != lx.pos {
				break
			}
			lx.advance()
			continue
		}
		break
	}
	// Exponent sign: 1e-3
	if lx.pos < len(lx.src) && (lx.src[lx.pos] == '+' || lx.src[lx.pos] == '-') {
		prev := lx.src[lx.pos-1]
		if prev == 'e' || prev == 'E' {
			lx.advance()
			for lx.pos < len(lx.src) && lx.src[lx.pos] >= '0' && lx.src[lx.pos] <= '9' {
				lx.advance()
			}
		}
	}
	text := lx.src[start:lx.pos]
	return token{kind: tNumber, text: text, bigint: strings.HasSuffix(text, "n"), line: line, col: col}, nil
}

func (lx *lexer) lexString(line, col int) (token, error) {
	quote := lx.src[lx.pos]
	lx.advance()
	var b strings.Builder
	for lx.pos < len(lx.src) {
		c := lx.src[lx.pos]
		if c == quote {
			lx.advance()
			return token{kind: tString, str: b.String(), line: line, col: col}, nil
		}
		if c == '\n' {
			break
		}
		if c == '\\' {
			r, write, err := lx.lexEscape()
			if err != nil {
				return token{}, err
			}
			if write {
				b.WriteRune(r)
			}
			continue
		}
		b.WriteRune(lx.advance())
	}
	return token{}, &lexError{msg: "unterminated string literal", line: line, col: col}
}

func (lx *lexer) lexEscape() (rune, bool, error) {
	lx.advance() // backslash
	if lx.pos >= len(lx.src) {
		return 0, false, lx.errAt("unterminated escape")
	}
	c := lx.src[lx.pos]
	simple := func(r rune) (rune, bool, error) {
		lx.advance()
		return r, true, nil
	}
	switch c {
	case 'n':
		return simple('\n')
	case 'r':
		return simple('\r')
	case 't':
		return simple('\t')
	case 'b':
		return simple('\b')
	case 'f':
		return simple('\f')
	case 'v':
		return simple('\v')
	case '0':
		return simple(0)
	case '\n':
		lx.advance()
		return 0, false, nil // line continuation contributes nothing
	case 'x':
		lx.advance()
		v, err := lx.lexHexEscape(2)
		return v, err == nil, err
	case 'u':
		lx.advance()
		if lx.peekByte() == '{' {
			lx.advance()
			v, err := lx.lexHexEscapeUntil('}')
			return v, err == nil, err
		}
		v, err := lx.lexHexEscape(4)
		return v, err == nil, err
	default:
		return simple(lx.advance())
	}
}

func (lx *lexer) lexHexEscape(n int) (rune, error) {
	var v int
	for i := 0; i < n; i++ {
		if lx.pos >= len(lx.src) {
			return 0, lx.errAt("unterminated hex escape")
		}
		d := hexVal(lx.src[lx.pos])
		if d < 0 {
			return 0, lx.errAt("invalid hex escape")
		}
		v = v*16 + d
		lx.advance()
	}
	return rune(v), nil
}

func (lx *lexer) lexHexEscapeUntil(end byte) (rune, error) {
	var v int
	for {
		if lx.pos >= len(lx.src) {
			return 0, lx.errAt("unterminated unicode escape")
		}
		if lx.src[lx.pos] == end {
			lx.advance()
			return rune(v), nil
		}
		d := hexVal(lx.src[lx.pos])
		if d < 0 {
			return 0, lx.errAt("invalid unicode escape")
		}
		v = v*16 + d
		lx.advance()
	}
}

func hexVal(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

func (lx *lexer) lexTemplate(line, col int) (token, error) {
	lx.advance() // opening backtick
	var b strings.Builder
	hasSub := false
	for lx.pos < len(lx.src) {
		c := lx.src[lx.pos]
		if c == '`' {
			lx.advance()
			kind := tTemplate
			if hasSub {
				kind = tTemplateSub
			}
			return token{kind: kind, str: b.String(), line: line, col: col}, nil
		}
		if c == '$' && lx.pos+1 < len(lx.src) && lx.src[lx.pos+1] == '{' {
			hasSub = true
			lx.advance()
			lx.advance()
			if err := lx.skipTemplateSubstitution(); err != nil {
				return token{}, err
			}
			continue
		}
		if c == '\\' {
			lx.advance()
			if lx.pos < len(lx.src) {
				b.WriteRune(lx.advance())
			}
			continue
		}
		b.WriteRune(lx.advance())
	}
	return token{}, &lexError{msg: "unterminated template literal", line: line, col: col}
}

// skipTemplateSubstitution consumes up to the matching } of a ${...} hole,
// tracking nested braces, strings, and templates approximately. The content
// is never evaluated (§4.2: substitutions are not-static), so exact
// tokenization inside the hole does not matter beyond finding its end.
func (lx *lexer) skipTemplateSubstitution() error {
	depth := 1
	for lx.pos < len(lx.src) && depth > 0 {
		c := lx.src[lx.pos]
		switch c {
		case '{':
			depth++
			lx.advance()
		case '}':
			depth--
			lx.advance()
		case '"', '\'':
			if _, err := lx.lexString(lx.line, lx.col); err != nil {
				return err
			}
		case '`':
			if _, err := lx.lexTemplate(lx.line, lx.col); err != nil {
				return err
			}
		default:
			lx.advance()
		}
	}
	if depth > 0 {
		return lx.errAt("unterminated template substitution")
	}
	return nil
}
