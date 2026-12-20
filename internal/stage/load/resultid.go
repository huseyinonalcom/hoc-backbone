package load

import (
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/model/diagnostics"
)

// isKnownResultID reports whether id can name a result: a
// row that is not a tool error, or a parametric broken-code pattern.
// Tool-error ids never become results, so an ignore entry
// naming one references a stale id.
func isKnownResultID(id string) bool {
	for _, e := range diagnostics.Table {
		if e.Class == "tool" {
			continue
		}
		if e.ID == id {
			return true
		}
		if strings.HasSuffix(e.ID, "<N>") && strings.HasPrefix(id, strings.TrimSuffix(e.ID, "<N>")) {
			return true
		}
		if strings.HasSuffix(e.ID, "<code>") && strings.HasPrefix(id, strings.TrimSuffix(e.ID, "<code>")) {
			return true
		}
	}
	return strings.HasPrefix(id, "backbone/ts/ts") || strings.HasPrefix(id, "backbone/dart/")
}
