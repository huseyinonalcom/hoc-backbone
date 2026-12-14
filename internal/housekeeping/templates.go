// Package housekeeping implements §3.3–§3.5: the managed gitignore block,
// the generated config, and the decision to skip both.
package housekeeping

import "strings"

// NoteMD is the exact §3.7 note, LF line endings.
const NoteMD = "# Backbone: nothing is scanned yet\n" +
	"\n" +
	"Backbone scans only what backbone.config.mts declares. Add at least one\n" +
	"entry to \"directories\" and declare the node types to track in \"nodeTypes\"\n" +
	"(constructor-based or language primitives such as\n" +
	"\"languagePrimitives.ts.function.exported\").\n"

// Skip reports whether housekeeping is skipped (§3.5).
func Skip(flag bool, env []string) bool {
	if flag {
		return true
	}
	if getenv(env, "BACKBONE_NO_HOUSEKEEPING") != "" {
		return true
	}
	ci := getenv(env, "CI")
	if ci == "" {
		return false
	}
	switch strings.ToLower(ci) {
	case "0", "false":
		return false
	default:
		return true
	}
}

func getenv(env []string, key string) string {
	prefix := key + "="
	for _, e := range env {
		if strings.HasPrefix(e, prefix) {
			return strings.TrimPrefix(e, prefix)
		}
	}
	return ""
}
