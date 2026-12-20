package tmplparse

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/nodectx"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/predpath"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
)

// Kind is the kind of a template node.
type Kind int

const (
	Text Kind = iota
	Value
	Each
	Fill
)

// Node is one parsed template node.
type Node struct {
	Kind Kind
	Text string  // Text
	Ref  string  // Value, Each: token name or path
	Key  []Term  // Fill
	Body []*Node // Each, Fill
}

// Term is one part of a fill key: a JSON string literal or a ref.
type Term struct {
	Lit   string
	Ref   string
	IsLit bool
}

// LoopRoots are bound inside #each blocks.
var LoopRoots = map[string]bool{"key": true, "value": true, "index": true}

type parser struct {
	shape  *config.TokenShape
	tokens map[string]config.Token
}

// checkRef accepts a token name or a path whose root is a node-context
// root, or a loop root inside #each.
func (p *parser) checkRef(ref string, inLoop bool) error {
	if _, ok := p.tokens[ref]; ok {
		return nil
	}
	root, _, err := predpath.Parse(ref)
	if err != nil {
		return fmt.Errorf("%q is neither a token nor a path: %v", ref, err)
	}
	if nodectx.Roots[root] || (inLoop && LoopRoots[root]) {
		return nil
	}
	return fmt.Errorf("%q is not a token and its root %q is not available here", ref, root)
}

// Parse reads a template. With a token shape, tags are the text
// between shape.Start and shape.End; without one, token names are
// matched literally and no blocks exist. blocks allows #each and fill tags.
func Parse(src string, shape *config.TokenShape, tokens map[string]config.Token, blocks bool) ([]*Node, error) {
	return (&parser{shape: shape, tokens: tokens}).parse(src, blocks)
}

func (p *parser) parse(src string, blocks bool) ([]*Node, error) {
	if p.shape == nil {
		return p.parseLiteral(src), nil
	}
	root := &Node{}
	stack := []*Node{root}
	loops, inFill := 0, false
	i := 0
	for {
		top := stack[len(stack)-1]
		j := strings.Index(src[i:], p.shape.Start)
		if j < 0 {
			appendText(top, src[i:])
			break
		}
		appendText(top, src[i:i+j])
		open := i + j + len(p.shape.Start)
		k := strings.Index(src[open:], p.shape.End)
		if k < 0 {
			return nil, fmt.Errorf("%s: unterminated tag", lineCol(src, i+j))
		}
		content := strings.TrimSpace(src[open : open+k])
		at := lineCol(src, i+j)
		i = open + k + len(p.shape.End)
		switch {
		case content == "#each" || strings.HasPrefix(content, "#each "):
			if !blocks {
				return nil, fmt.Errorf("%s: #each is not allowed here", at)
			}
			ref := strings.TrimSpace(strings.TrimPrefix(content, "#each"))
			if err := p.checkRef(ref, loops > 0); err != nil {
				return nil, fmt.Errorf("%s: %v", at, err)
			}
			n := &Node{Kind: Each, Ref: ref}
			top.Body = append(top.Body, n)
			stack = append(stack, n)
			loops++
		case content == "/each":
			if top.Kind != Each {
				return nil, fmt.Errorf("%s: /each without #each", at)
			}
			stack = stack[:len(stack)-1]
			loops--
		case content == "fill" || strings.HasPrefix(content, "fill "):
			if !blocks {
				return nil, fmt.Errorf("%s: fill is not allowed here", at)
			}
			if inFill {
				return nil, fmt.Errorf("%s: fill regions do not nest", at)
			}
			terms, err := p.parseKey(strings.TrimSpace(strings.TrimPrefix(content, "fill")), loops > 0)
			if err != nil {
				return nil, fmt.Errorf("%s: %v", at, err)
			}
			n := &Node{Kind: Fill, Key: terms}
			top.Body = append(top.Body, n)
			stack = append(stack, n)
			inFill = true
		case content == "/fill":
			if top.Kind != Fill {
				return nil, fmt.Errorf("%s: /fill without fill", at)
			}
			stack = stack[:len(stack)-1]
			inFill = false
		default:
			if err := p.checkRef(content, loops > 0); err != nil {
				return nil, fmt.Errorf("%s: %v", at, err)
			}
			top.Body = append(top.Body, &Node{Kind: Value, Ref: content})
		}
	}
	if len(stack) != 1 {
		if stack[len(stack)-1].Kind == Each {
			return nil, fmt.Errorf("#each %q is not closed", stack[len(stack)-1].Ref)
		}
		return nil, fmt.Errorf("fill is not closed")
	}
	return root.Body, nil
}

// parseKey reads the terms of a fill key: JSON strings and refs
// separated by whitespace, concatenated when rendered.
func (p *parser) parseKey(s string, inLoop bool) ([]Term, error) {
	var out []Term
	for s != "" {
		if s[0] == '"' {
			end := 1
			for end < len(s) && s[end] != '"' {
				if s[end] == '\\' {
					end++
				}
				end++
			}
			if end >= len(s) {
				return nil, fmt.Errorf("fill key has an unterminated string")
			}
			lit, err := strconv.Unquote(s[:end+1])
			if err != nil {
				return nil, fmt.Errorf("fill key string %s: %v", s[:end+1], err)
			}
			out = append(out, Term{Lit: lit, IsLit: true})
			s = strings.TrimSpace(s[end+1:])
			continue
		}
		end := strings.IndexAny(s, " \t\r\n")
		if end < 0 {
			end = len(s)
		}
		ref := s[:end]
		if err := p.checkRef(ref, inLoop); err != nil {
			return nil, err
		}
		out = append(out, Term{Ref: ref})
		s = strings.TrimSpace(s[end:])
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("fill needs a key")
	}
	return out, nil
}

// parseLiteral splits src on literal token names, longest first.
func (p *parser) parseLiteral(src string) []*Node {
	names := make([]string, 0, len(p.tokens))
	for name := range p.tokens {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		if len(names[i]) != len(names[j]) {
			return len(names[i]) > len(names[j])
		}
		return names[i] < names[j]
	})
	root := &Node{}
	start := 0
	for i := 0; i < len(src); {
		matched := ""
		for _, name := range names {
			if strings.HasPrefix(src[i:], name) {
				matched = name
				break
			}
		}
		if matched == "" {
			i++
			continue
		}
		appendText(root, src[start:i])
		root.Body = append(root.Body, &Node{Kind: Value, Ref: matched})
		i += len(matched)
		start = i
	}
	appendText(root, src[start:])
	return root.Body
}

func appendText(n *Node, s string) {
	if s == "" {
		return
	}
	n.Body = append(n.Body, &Node{Kind: Text, Text: s})
}

// lineCol formats a byte offset as line:col (1-based, code points).
func lineCol(src string, off int) string {
	line, col := position(src, off)
	return fmt.Sprintf("%d:%d", line, col)
}

func position(src string, off int) (int, int) {
	line := 1 + strings.Count(src[:off], "\n")
	lineStart := strings.LastIndex(src[:off], "\n") + 1
	return line, len([]rune(src[lineStart:off])) + 1
}
