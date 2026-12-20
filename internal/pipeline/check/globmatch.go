package check

import (
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/segmatch"
)

// globMatch matches an id glob: segments split on '.' and '~', '*'
// matches one segment (with in-segment wildcards), '**' zero or more.
func globMatch(pattern, id string) bool {
	return segmatch.Match(splitID(pattern), splitID(id))
}

func splitID(id string) []string {
	return strings.FieldsFunc(id, func(r rune) bool { return r == '.' || r == '~' })
}
