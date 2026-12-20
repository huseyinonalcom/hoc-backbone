// Package maskmatch matches a compiled mask against a slash path.
package maskmatch

import (
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/mask"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/segmatch"
)

// Match reports whether m matches the whole slash path.
func Match(m mask.Mask, path string) bool {
	return segmatch.Match(m.Segments, strings.Split(path, "/"))
}
