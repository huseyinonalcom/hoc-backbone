package hkskip

import "strings"

// Skip reports whether housekeeping is skipped: the flag,
// BACKBONE_NO_HOUSEKEEPING, or a CI value other than 0/false.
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
