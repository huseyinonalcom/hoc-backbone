// Hand-written satellite (not generated): decl-ID escaping constants
// for the Go adapter, mirroring protocol/escape.go so adapter-emitted
// IDs match the kernel's. The wire types in protocol.go are generated
// from schema/adapter-protocol.schema.json.
package protocol

// Reserved character sets for esc.Esc: each replaces % and its reserved
// characters by %XX per UTF-8 byte (upper-case hex). Structural
// separators are never escaped.
const (
	ReservedSegment   = "#@|~"    // one declaration-name segment
	ReservedMemberKey = "#@|~.[]" // a member key or Go map key
	ReservedPath      = "#|~"     // a file path inside a declaration id
	ReservedNestedKey = ".~[]#|"  // one nested-node-id props key
	ReservedExtModule = "#|~"     // an external reference module
	ReservedExtName   = "#@|~"    // an external reference name
)
