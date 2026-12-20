// Package maskprefix matches a mask with directory-entry semantics.
package maskprefix

import (
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/mask"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/maskmatch"
)

// Match reports whether m matches the file path itself or any
// ancestor directory of it.
func Match(m mask.Mask, filePath string) bool {
	segs := strings.Split(filePath, "/")
	for i := 1; i <= len(segs); i++ {
		if maskmatch.Match(m, strings.Join(segs[:i], "/")) {
			return true
		}
	}
	return false
}
