package ir

import (
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/protocol"
)

// EdgeKey is the §1 edge key: F `|` T `|` kind. An unresolved T is escaped
// with reserved { | } first.
func EdgeKey(from, to, kind string, unresolved bool) string {
	if unresolved {
		to = protocol.EscWith(to, "|")
	}
	return from + "|" + to + "|" + kind
}

// ImportKey is the §1 import key: P `#` S, P escaped with reserved { # | ~ },
// S the specifier unescaped.
func ImportKey(file, specifier string) string {
	return EscPath(file) + "#" + specifier
}

// SplitEdgeKey splits an edge key at the first and last `|`.
func SplitEdgeKey(key string) (from, to, kind string, ok bool) {
	first := strings.Index(key, "|")
	last := strings.LastIndex(key, "|")
	if first < 0 || last <= first {
		return "", "", "", false
	}
	return key[:first], key[first+1 : last], key[last+1:], true
}
