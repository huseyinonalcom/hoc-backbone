// Package edgekey builds edge keys.
package edgekey

import "github.com/huseyinonalcom/hoc-backbone/protocol/esc"

// Build is the edge key: F `|` T `|` kind. An unresolved T is escaped
// with reserved { | } first.
func Build(from, to, kind string, unresolved bool) string {
	if unresolved {
		to = esc.Esc(to, "|")
	}
	return from + "|" + to + "|" + kind
}
