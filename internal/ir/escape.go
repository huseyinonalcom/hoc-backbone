package ir

import "github.com/huseyinonalcom/hoc-backbone/protocol"

// Escaping (§1) implementations live in the shared protocol module;
// these wrappers keep the ir package API unchanged.

// EscSegment escapes one declaration-name segment ({# @ | ~}).
func EscSegment(s string) string { return protocol.EscSegment(s) }

// EscMemberKey escapes a member key or Go map key (segment set + {. [ ]}).
func EscMemberKey(s string) string { return protocol.EscMemberKey(s) }

// EscPath escapes a file path inside a declaration id ({# | ~}).
func EscPath(s string) string { return protocol.EscPath(s) }

// EscNestedKey escapes one nested-node-id props key ({. ~ [ ] # |}).
func EscNestedKey(s string) string { return protocol.EscNestedKey(s) }

// EscExtModule escapes an external reference module ({# | ~}).
func EscExtModule(s string) string { return protocol.EscExtModule(s) }

// EscExtName escapes an external reference name ({# @ | ~}).
func EscExtName(s string) string { return protocol.EscExtName(s) }

// DeclID builds a declaration id (§9.1): decl:<esc path>#<escaped name>.
func DeclID(path, name string) string { return protocol.DeclID(path, name) }

// ExtRef builds an external reference (§8.2): ext:<esc module>#<esc name>.
func ExtRef(module, name string) string { return protocol.ExtRef(module, name) }
