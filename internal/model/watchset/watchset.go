package watchset

import "regexp"

// Set is what the generators of a configuration read besides the
// IR: their templates and the files matching their output paths. A
// change to any of them can change the generator results.
type Set struct {
	// Globs are repo-relative glob patterns covering every watched
	// file, sorted and deduplicated.
	Globs []string
	// Exact holds templates and untagged output paths.
	Exact map[string]bool
	// Patterns match the paths tagged output templates can render.
	Patterns []*regexp.Regexp
}
