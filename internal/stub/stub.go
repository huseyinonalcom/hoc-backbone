// Package stub marks kernel behaviour that Draft v3.9 specifies and this
// starter does not implement yet.
package stub

import "fmt"

// Error is a not-implemented marker. Callers that need a spec tool error
// should translate it; the empty-configuration path never returns one.
type Error struct {
	Section string
	What    string
}

func (e Error) Error() string {
	return fmt.Sprintf("TODO(%s): %s is not implemented in this starter", e.Section, e.What)
}

// TODO returns an Error citing a spec section.
func TODO(section, what string) error {
	return Error{Section: section, What: what}
}
