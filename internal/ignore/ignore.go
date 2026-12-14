// Package ignore matches the ignore list (§14).
package ignore

import (
	"github.com/hoc/backbone/internal/config"
	"github.com/hoc/backbone/internal/ir"
	"github.com/hoc/backbone/internal/stub"
)

// Match suppresses or downgrades raw results (§14.2, §5.6 step 5).
//
// TODO(§14.1): exactly one subject (node, declaration, file, target).
// TODO(§14.2): edgeTo selector. TODO(§14.3): ignorePolicy.forbid.
// TODO(§14.4): used, stale, and unreachable facts. Partial runs (§14.4)
// must not mark an entry stale.
func Match(entries []config.IgnoreEntry, results []ir.Result) (kept, suppressed []ir.Result, status []ir.IgnoreStatus, err error) {
	return nil, nil, nil, stub.TODO("§14", "ignore matching")
}
