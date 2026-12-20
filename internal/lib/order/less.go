// Package order is the canonical string order.
package order

import "unicode/utf16"

// Less compares two strings in JCS string order: UTF-16 code units.
func Less(a, b string) bool {
	au := utf16.Encode([]rune(a))
	bu := utf16.Encode([]rune(b))
	for i := 0; i < len(au) && i < len(bu); i++ {
		if au[i] != bu[i] {
			return au[i] < bu[i]
		}
	}
	return len(au) < len(bu)
}
