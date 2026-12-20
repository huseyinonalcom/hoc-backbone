package esc

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Esc replaces % and every character of reserved in s by %XX per UTF-8
// byte (upper-case hex).
func Esc(s string, reserved string) string {
	var b strings.Builder
	for _, r := range s {
		if r == '%' || strings.ContainsRune(reserved, r) {
			var buf [4]byte
			n := utf8.EncodeRune(buf[:], r)
			for _, c := range buf[:n] {
				fmt.Fprintf(&b, "%%%02X", c)
			}
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
