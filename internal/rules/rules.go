// Package rules evaluates config rules and directory entries (§13) and applies
// preset qualification and overrides (§5.3, §5.5).
package rules

import (
	"github.com/hoc/backbone/internal/config"
	"github.com/hoc/backbone/internal/ir"
	"github.com/hoc/backbone/internal/stub"
)

// Qualify prefixes ids declared in a preset (§5.3): dag-cycle in recommended
// becomes recommended/dag-cycle. Root ids stay unqualified. Node type names
// are not namespaced.
//
// TODO(§5.3): resolve unqualified references inside the preset, and rewrite
// tag-path segments that name a hook the preset declares.
func Qualify(presetName, id string) string {
	if presetName == "" || stringsContainsSlash(id) {
		return id
	}
	return presetName + "/" + id
}

func stringsContainsSlash(s string) bool {
	for _, r := range s {
		if r == '/' {
			return true
		}
	}
	return false
}

// ApplyOverrides applies root overrides (§5.5).
//
// TODO(§5.5): rules to off or a severity, hooks to off or a field replace,
// generators to off. Unknown keys warn backbone/config/stale-reference.
// TODO(§5.6): severity precedence is base, class default, overrides, CLI, ignore.
func ApplyOverrides(cfg *config.Config, cli map[string]string) error {
	return stub.TODO("§5.5", "overrides")
}

// Evaluate produces raw results for rules and directory entries (§13).
//
// TODO(§13.3): condition forms. TODO(§13.7): directory containment.
// TODO(§13.8): import rules. Overridden-off rules are not evaluated (§16.1 S9).
func Evaluate(doc ir.IR, cfg *config.Config) ([]ir.Result, error) {
	return nil, stub.TODO("§13", "rule evaluation")
}
