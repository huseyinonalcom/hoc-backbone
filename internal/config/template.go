package config

// UntypedTemplate is the exact §3.4 template used when package "backbone" does not resolve.
const UntypedTemplate = "export default {};\n"

// TypedTemplate is the exact §3.4 template used when package "backbone" resolves.
const TypedTemplate = "import type { BackboneConfig } from \"backbone\";\n\nexport default {} satisfies BackboneConfig;\n"

// IsTemplate reports whether b is exactly a §3.4 template (LF
// terminated), so emptiness is decided without parsing (§2.3).
func IsTemplate(b []byte) bool {
	s := string(b)
	return s == UntypedTemplate || s == TypedTemplate
}
