// Package masknorm normalises directory-entry masks.
package masknorm

import (
	"strings"

	"golang.org/x/text/unicode/norm"
)

// Normalize applies directory-entry normalisation: NFC, and a
// slashless wildcard mask becomes **/<mask>. Output masks are never
// normalised.
func Normalize(raw string) string {
	m := norm.NFC.String(raw)
	if !strings.Contains(m, "/") && strings.Contains(m, "*") {
		m = "**/" + m
	}
	return m
}
