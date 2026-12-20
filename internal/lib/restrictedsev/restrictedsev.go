package restrictedsev

import (
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/model/diagnostics"
)

// Restricted reports ids that --severity must not set:
// kernel-fault, broken-code ids, and tool-error ids.
func Restricted(id string) bool {
	if id == "backbone/kernel-fault" {
		return true
	}
	for _, e := range diagnostics.Table {
		if e.Class == "tool" && e.ID == id {
			return true
		}
	}
	if strings.HasPrefix(id, "backbone/ts/ts") || strings.HasPrefix(id, "backbone/dart/") {
		return true
	}
	switch id {
	case "backbone/go/syntax", "backbone/go/load",
		"backbone/harvest/unreadable", "backbone/harvest/dependency-missing":
		return true
	default:
		return false
	}
}
