// Hand-written satellite (not generated): decl-ID escaping for the
// Go adapter, mirroring the canonical implementation in
// protocol/escape.go so adapter-emitted IDs match the kernel's.
// The wire types in protocol.go are generated from
// schema/adapter-protocol.schema.json.
package protocol

import (
	"fmt"
	"strings"
)

// Escaping (§1): esc_R replaces % and every reserved character by %XX per
// UTF-8 byte (upper-case hex). Structural separators are never escaped.

// EscWith escapes s with a caller-chosen reserved set (used by ir.EdgeKey).
func EscWith(s string, reserved string) string { return escWith(s, reserved) }

func escWith(s string, reserved string) string {
	var b strings.Builder
	for _, r := range s {
		if r == '%' || strings.ContainsRune(reserved, r) {
			var buf [4]byte
			n := encodeRune(buf[:0], r)
			for _, c := range buf[:n] {
				fmt.Fprintf(&b, "%%%02X", c)
			}
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func encodeRune(dst []byte, r rune) int {
	n := 0
	for _, c := range string(r) {
		dst[n] = byte(c)
		n++
	}
	return n
}

// EscSegment escapes one declaration-name segment ({# @ | ~}).
func EscSegment(s string) string { return escWith(s, "#@|~") }

// EscMemberKey escapes a member key or Go map key (segment set + {. [ ]}).
func EscMemberKey(s string) string { return escWith(s, "#@|~.[]") }

// EscPath escapes a file path inside a declaration id ({# | ~}).
func EscPath(s string) string { return escWith(s, "#|~") }

// EscNestedKey escapes one nested-node-id props key ({. ~ [ ] # |}).
func EscNestedKey(s string) string { return escWith(s, ".~[]#|") }

// EscExtModule escapes an external reference module ({# | ~}).
func EscExtModule(s string) string { return escWith(s, "#|~") }

// EscExtName escapes an external reference name ({# @ | ~}).
func EscExtName(s string) string { return escWith(s, "#@|~") }

// DeclID builds a declaration id (§9.1): decl:<esc path>#<escaped name>.
func DeclID(path, name string) string {
	return "decl:" + EscPath(path) + "#" + name
}

// ExtRef builds an external reference (§8.2): ext:<esc module>#<esc name>.
func ExtRef(module, name string) string {
	return "ext:" + EscExtModule(module) + "#" + EscExtName(name)
}
