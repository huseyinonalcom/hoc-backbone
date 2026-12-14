// Package presets embeds the normative recommended preset (Appendix B).
package presets

import _ "embed"

// Recommended is the exact Appendix B document, embedded in the kernel (§4.3).
//
//go:embed recommended.json
var Recommended []byte
