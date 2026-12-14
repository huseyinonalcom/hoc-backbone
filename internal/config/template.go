package config

import "strings"

// UntypedTemplate is the exact §3.4 template used when package "backbone" does not resolve.
const UntypedTemplate = "export default {};\n"

// TypedTemplate is the exact §3.4 template used when package "backbone" resolves.
const TypedTemplate = "import type { BackboneConfig } from \"backbone\";\n\nexport default {} satisfies BackboneConfig;\n"

// IsTemplate reports whether b is a §3.4 template, so emptiness is decided
// without parsing (§2.3). The LF-terminated bytes and the same bytes without
// the final LF both match.
func IsTemplate(b []byte) bool {
	s := string(b)
	return s == UntypedTemplate || s == TypedTemplate ||
		s == strings.TrimSuffix(UntypedTemplate, "\n") ||
		s == strings.TrimSuffix(TypedTemplate, "\n")
}
