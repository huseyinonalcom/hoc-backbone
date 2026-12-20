package tmplpattern

import (
	"regexp"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/tmplparse"
)

// Pattern returns a regular expression matching every path the
// parsed output template can render, the literal directory prefix
// before the first tag, and whether the template has any tag.
func Pattern(nodes []*tmplparse.Node) (*regexp.Regexp, string, bool) {
	var b strings.Builder
	b.WriteString("^")
	prefix, tagged := "", false
	for _, n := range nodes {
		if n.Kind == tmplparse.Text {
			b.WriteString(regexp.QuoteMeta(n.Text))
			if !tagged {
				prefix += n.Text
			}
			continue
		}
		b.WriteString(".+")
		tagged = true
	}
	b.WriteString("$")
	if i := strings.LastIndex(prefix, "/"); i >= 0 {
		prefix = prefix[:i]
	} else {
		prefix = ""
	}
	return regexp.MustCompile(b.String()), prefix, tagged
}
